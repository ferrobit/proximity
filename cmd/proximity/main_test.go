package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCheckHealth_Status(t *testing.T) {
	code := http.StatusOK
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter,
		request *http.Request) {
		require.Equal(t, "/api/session", request.URL.Path)
		writer.WriteHeader(code)
	}))
	defer server.Close()
	require.NoError(t, checkHealth(server.Listener.Addr().String(), false))
	t.Setenv("PROXIMITY_LISTEN", server.Listener.Addr().String())
	require.NoError(t, run([]string{"health"}))
	{
		code = http.StatusInternalServerError
		require.EqualError(t, checkHealth(server.Listener.Addr().String(), false),
			"unexpected response status (500)")
	}
	{
		require.ErrorContains(t, checkHealth("no-port", false),
			`cannot parse "no-port" as listen address`)
		require.ErrorContains(t, checkHealth("0.0.0.0:1", false), "failed to get session state")
		require.ErrorContains(t, checkHealth(":1", false), "failed to get session state")
		require.ErrorContains(t, checkHealth("127.0.0.1:1", false), "failed to get session state")
	}
}

func TestCheckHealth_TLS(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter,
		request *http.Request) {
		require.Equal(t, "/api/session", request.URL.Path)
	}))
	defer server.Close()
	require.NoError(t, checkHealth(server.Listener.Addr().String(), true))
	require.ErrorContains(t, checkHealth(server.Listener.Addr().String(), false),
		"unexpected response status (400)")
	t.Setenv("PROXIMITY_LISTEN", server.Listener.Addr().String())
	t.Setenv("PROXIMITY_TLS", "on")
	require.NoError(t, run([]string{"health"}))
}

func TestEnabled_Values(t *testing.T) {
	for _, value := range []string{"1", "on", "TRUE", " yes "} {
		require.True(t, enabled(value), value)
	}
	for _, value := range []string{"", "0", "off", "false", "no"} {
		require.False(t, enabled(value), value)
	}
}

func TestLookup_Fallback(t *testing.T) {
	t.Setenv("PROXIMITY_TEST_VALUE", "")
	require.Equal(t, "fallback", lookup("PROXIMITY_TEST_VALUE", "fallback"))
	t.Setenv("PROXIMITY_TEST_VALUE", "value")
	require.Equal(t, "value", lookup("PROXIMITY_TEST_VALUE", "fallback"))
}

func TestRun_Arguments(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "environment.json")
	t.Setenv("route_vpn_gateway", "10.8.0.1")
	require.NoError(t, run([]string{"hook", path}))
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Contains(t, string(data), `"route_vpn_gateway":"10.8.0.1"`)
	{
		require.ErrorContains(t, run([]string{"-unknown"}), "failed to parse arguments")
		blocker := filepath.Join(directory, "file")
		require.NoError(t, os.WriteFile(blocker, []byte("x"), 0o600))
		require.ErrorContains(t, run([]string{"-config", filepath.Join(blocker, "config")}),
			"server.New failed")
	}
	{
		state, credentials := filepath.Join(directory, "auth.json"),
			filepath.Join(directory, "credentials.txt")
		require.NoError(t, os.WriteFile(state, []byte(`{"users":[{"name":"bob",`+
			`"password":"builder"}]}`), 0o600))
		require.NoError(t, os.WriteFile(credentials, []byte("bob\nbuilder\n"), 0o600))
		require.NoError(t, run([]string{"verify", state, credentials}))
		require.NoError(t, os.WriteFile(credentials, []byte("bob\nwrong\n"), 0o600))
		require.EqualError(t, run([]string{"verify", state, credentials}),
			"invalid password of user 'bob'")
	}
}

type JMPBuf struct {
}

func (buf *JMPBuf) Set() bool {
	return true
}

func (buf *JMPBuf) Jump() {
	// for debug purpose can execute GC
}

var one, two JMPBuf

func Exported() {
	if one.Set() {
		fmt.Println("one: set")
		Internal()
	} else {
		fmt.Println("one: jumped")
		two.Jump()
	}
}

func Internal() {
	// allocate some memory
	s := "some_string"
	p := &s // should keep tracked by GC
	fmt.Println("internal: enter")
	if two.Set() {
		one.Jump()
	} else {
		fmt.Println("two: jumped")
	}
	fmt.Println("internal: " + *p)
}
