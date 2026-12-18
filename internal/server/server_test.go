package server

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/stretchr/testify/require"

	"proximity/internal/clock"
	"proximity/internal/config"
	"proximity/internal/link"
	"proximity/internal/router"
	"proximity/internal/tools"
	"proximity/web"
)

const sampleKey = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="
const sampleTunnel = "[Interface]\nPrivateKey = " + sampleKey + "\nAddress = 10.8.1.2/32\n" +
	"[Peer]\nPublicKey = " + sampleKey + "\nEndpoint = vpn.example.com:51820\n"
const sampleOpenVPN = "client\ndev tun\nremote vpn.example.com 1194 udp\n"

func makeServer(t *testing.T) *Server {
	directory := t.TempDir()
	tool := filepath.Join(directory, "ip")
	require.NoError(t, os.WriteFile(tool, []byte("#!/bin/bash\nexit 1\n"), 0o700))
	geodata := filepath.Join(directory, "geodata")
	require.NoError(t, os.MkdirAll(geodata, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(geodata, "geosite.dat"), []byte("geo"), 0o600))
	t.Setenv("PROXIMITY_ADMIN_USER", "admin")
	t.Setenv("PROXIMITY_ADMIN_PASSWORD", "secret123")
	timeClock := clock.NewWith(filepath.Join(directory, "clock.json"),
		func(_ context.Context, _ string, _ int) (time.Duration, error) {
			return 250 * time.Millisecond, nil
		}, func() (bool, error) {
			return true, nil
		})
	server, err := New(Options{Version: "test", Listen: "127.0.0.1:0",
		ConfigPath: filepath.Join(directory, "config"), RunPath: filepath.Join(directory, "run"),
		GeodataPath: geodata, Executable: "/usr/local/bin/proximity", MihomoBinary: "/bin/false",
		Tools: link.Tools{IP: tool}, Clock: timeClock, Logf: t.Logf})
	require.NoError(t, err)
	t.Cleanup(server.manager.Close)
	t.Cleanup(server.sites.Close)
	t.Cleanup(timeClock.Close)
	require.FileExists(t, filepath.Join(directory, "config", "mihomo", "geosite.dat"))
	return server
}

func call(t *testing.T, server *Server, cookie *http.Cookie, method string, path string,
	body any) (int, map[string]any, *http.Cookie) {
	buffer := bytes.Buffer{}
	if body != nil {
		require.NoError(t, json.NewEncoder(&buffer).Encode(body))
	}
	request := httptest.NewRequest(method, path, &buffer)
	request.Header.Set("X-Requested-With", "test")
	if cookie != nil {
		request.AddCookie(cookie)
	}
	recorder := httptest.NewRecorder()
	server.mux.ServeHTTP(recorder, request)
	result, raw := map[string]any{}, json.RawMessage{}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &raw), recorder.Body.String())
	if json.Unmarshal(raw, &result) != nil {
		list := []any{}
		require.NoError(t, json.Unmarshal(raw, &list))
		result["list"] = list
	}
	for _, item := range recorder.Result().Cookies() {
		if item.Name == cookieName {
			return recorder.Code, result, item
		}
	}
	return recorder.Code, result, nil
}

func fetch(server *Server, path string) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	server.mux.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
	return recorder
}

func login(t *testing.T, server *Server, name string, password string) *http.Cookie {
	code, _, cookie := call(t, server, nil, http.MethodPost, "/api/login",
		loginRequest{Username: name, Password: password})
	require.Equal(t, http.StatusOK, code)
	require.NotNil(t, cookie)
	return cookie
}

func send(t *testing.T, server *Server, cookie *http.Cookie, method string, path string,
	body any) map[string]any {
	code, result, _ := call(t, server, cookie, method, path, body)
	require.Equal(t, http.StatusOK, code, result)
	return result
}

func failureCounts(guard *loginGuard) map[string]int {
	result := map[string]int{}
	for key, failure := range guard.failures {
		result[key] = failure.count
	}
	return result
}

func TestLoadCertificate_Files(t *testing.T) {
	directory := t.TempDir()
	{
		certificate, message, err := loadCertificate(Options{ConfigPath: directory})
		require.NoError(t, err)
		require.Nil(t, certificate)
		require.Empty(t, message)
	}
	options := Options{ConfigPath: directory, TLS: true}
	certificatePath := filepath.Join(directory, tlsFolder, tlsCertificateName)
	keyPath := filepath.Join(directory, tlsFolder, tlsKeyName)
	{
		certificate, message, err := loadCertificate(options)
		require.NoError(t, err)
		require.NotNil(t, certificate)
		require.Equal(t, "created self-signed TLS certificate '"+certificatePath+"'", message)
		require.FileExists(t, keyPath)
		certificate, message, err = loadCertificate(options)
		require.NoError(t, err)
		require.NotNil(t, certificate)
		require.Empty(t, message)
	}
	{
		certificate, message, err := loadCertificate(Options{TLS: true,
			TLSCertificate: certificatePath, TLSKey: keyPath})
		require.NoError(t, err)
		require.NotNil(t, certificate)
		require.Empty(t, message)
		_, _, err = loadCertificate(Options{TLS: true, TLSCertificate: certificatePath})
		require.EqualError(t, err, "TLS certificate and key must be given together")
		_, _, err = loadCertificate(Options{TLS: true, TLSCertificate: keyPath, TLSKey: keyPath})
		require.ErrorContains(t, err, "failed to load TLS certificate '"+keyPath+"'")
	}
	{
		blocker := filepath.Join(directory, "file")
		require.NoError(t, os.WriteFile(blocker, []byte("x"), 0o600))
		_, _, err := loadCertificate(Options{TLS: true, ConfigPath: blocker})
		require.ErrorContains(t, err, "failed to make TLS certificate: failed to check file")
		other := t.TempDir()
		require.NoError(t, os.MkdirAll(filepath.Join(other, tlsFolder, tlsKeyName), 0o700))
		_, _, err = loadCertificate(Options{TLS: true, ConfigPath: other})
		require.ErrorContains(t, err, "failed to make TLS certificate: failed to rename file")
	}
}

func TestLoginGuard_Lockout(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	guard := makeLoginGuard(func() time.Time {
		return now
	})
	keys := loginKeys(remoteHost("192.0.2.7:4100"), " Admin ")
	require.Equal(t, []string{"address 192.0.2.7", "user admin"}, keys)
	require.Equal(t, "bad address", remoteHost("bad address"))
	for index := range loginFreeFailures - 1 {
		count, lockout := guard.fail(keys)
		require.Equal(t, index+1, count)
		require.Zero(t, lockout)
		require.Zero(t, guard.locked(keys))
	}
	{
		count, lockout := guard.fail(keys)
		require.Equal(t, loginFreeFailures, count)
		require.Equal(t, time.Minute, lockout)
		require.Equal(t, time.Minute, guard.locked(keys))
		require.Equal(t, time.Minute, guard.locked(loginKeys("192.0.2.7", "other")))
		require.Equal(t, time.Minute, guard.locked(loginKeys("192.0.2.8", "admin")))
		require.Zero(t, guard.locked(loginKeys("192.0.2.8", "other")))
	}
	{
		now = now.Add(time.Minute)
		require.Zero(t, guard.locked(keys))
		_, lockout := guard.fail(keys)
		require.Equal(t, 2*time.Minute, lockout)
		now = now.Add(30 * time.Second)
		require.Equal(t, 90*time.Second, guard.locked(keys))
	}
	{
		for range 20 {
			guard.fail(keys)
		}
		_, lockout := guard.fail(keys)
		require.Equal(t, loginMaxLockout, lockout)
	}
	{
		guard.succeed(keys)
		require.Zero(t, guard.locked(keys))
		count, _ := guard.fail(keys)
		require.Equal(t, 1, count)
		now = now.Add(loginMemory + time.Second)
		count, _ = guard.fail(keys)
		require.Equal(t, 1, count)
	}
	{
		for index := range loginPruneSize {
			guard.fail(loginKeys("198.51.100.1", fmt.Sprintf("user%v", index)))
		}
		require.Len(t, guard.failures, loginPruneSize+3)
		now = now.Add(2 * time.Minute)
		guard.fail(loginKeys("198.51.100.2", "late"))
		require.Equal(t, map[string]int{"address 198.51.100.1": loginPruneSize,
			"address 198.51.100.2": 1, "user late": 1}, failureCounts(guard))
	}
}

func TestRedact_Hysteria2(t *testing.T) {
	source := config.Outbound{ID: "hy", Type: config.TypeHysteria2,
		Hysteria2: &config.Hysteria2Options{Server: "hy.test", Port: 443, Password: "secret",
			Obfs: config.ObfsSalamander, ObfsPassword: "mask"}}
	result := redact(source)
	require.Equal(t, config.Hysteria2Options{Server: "hy.test", Port: 443,
		Obfs: config.ObfsSalamander}, *result.Hysteria2)
	require.Equal(t, "secret", source.Hysteria2.Password)
	require.Equal(t, "mask", source.Hysteria2.ObfsPassword)
}

func TestRedact_SSH(t *testing.T) {
	source := config.Outbound{ID: "ssh", Type: config.TypeSSH, SSH: &config.SSHOptions{
		Server: "vps.test", Port: 22, Username: "root", Password: "ssh-password", PrivateKey: "KEY",
		PrivateKeyPassphrase: "phrase", HostKey: "ssh-ed25519 AAAA"}}
	result := redact(source)
	require.Equal(t, config.SSHOptions{Server: "vps.test", Port: 22, Username: "root",
		HostKey: "ssh-ed25519 AAAA"}, *result.SSH)
	require.Equal(t, "KEY", source.SSH.PrivateKey)
	masked := maskOutbound(source)
	data := string(marshalReport(config.Config{Outbounds: []config.Outbound{masked}}))
	for _, secret := range []string{"root", "ssh-password", "KEY", "phrase"} {
		require.NotContains(t, data, `"`+secret+`"`)
	}
	require.Contains(t, data, "ssh-ed25519 AAAA")
}

func TestRedact_WireGuard(t *testing.T) {
	text := "[Interface]\nPrivateKey = private-value\nAddress = 10.0.0.2\n[Peer]\n" +
		"PublicKey = public-value\nPresharedKey = shared-value\nEndpoint = wg.test:51820\n"
	source := config.Outbound{ID: "wg", Type: config.TypeWireGuard,
		WireGuard: &config.WireGuardOptions{Config: text, UseDNS: true}}
	result := redact(source)
	require.Equal(t, config.WireGuardOptions{UseDNS: true}, *result.WireGuard)
	require.Equal(t, text, source.WireGuard.Config)
	masked := maskOutbound(source)
	require.Equal(t, strings.NewReplacer("private-value", redactedValue, "shared-value",
		redactedValue).Replace(text), masked.WireGuard.Config)
	require.Equal(t, text, source.WireGuard.Config)
}

func TestMaskConfig_Secrets(t *testing.T) {
	source := config.Config{Secret: "session-secret",
		Users: []config.User{{Name: "admin", PasswordHash: "hash-value"}},
		Outbounds: []config.Outbound{{ID: "socks", Type: config.TypeSocks5,
			Socks5: &config.Socks5Options{Username: "alice", Password: "socks-password"}},
			{ID: "http", Type: config.TypeHTTP, HTTP: &config.HTTPOptions{Password: "http-password"}},
			{ID: "hy", Type: config.TypeHysteria2, Hysteria2: &config.Hysteria2Options{
				Password: "hy-password", ObfsPassword: "obfs-password"}},
			{ID: "vpn", Type: config.TypeOpenVPN, OpenVPN: &config.OpenVPNOptions{
				Config: "remote vpn.test 1194\n<ca>\nCA-DATA\n</ca>\n<key>\nKEY-DATA\n</key>\n" +
					"<a>\nx\n</b>\n", Password: "vpn-password", OTPKey: "otp-secret"}},
			{ID: "awg", Type: config.TypeAmneziaWG, AmneziaWG: &config.AmneziaWGOptions{
				Config: "[Interface]\nPrivateKey = PRIVATE\nAddress = 10.0.0.2/32\n[Peer]\n" +
					"presharedkey=SHARED\nEndpoint = 192.0.2.1:51820\n"}}},
		Inbounds: []config.Inbound{{ID: "in",
			Users:  []config.InboundUser{{Name: "bob", Password: "bob-password"}},
			Socks5: &config.Socks5Server{Key: "tls-key"},
			OpenVPN: &config.OpenVPNServer{CAKey: "ca-key", Key: "server-key",
				ClientKey: "client-key", TLSCrypt: "crypt-key", OTPKey: "inbound-otp"}}},
		Legacy: config.Legacy{Endpoints: []config.Outbound{{ID: "old"}}}}
	result := maskConfig(source)
	require.Equal(t, "session-secret", source.Secret)
	require.Equal(t, "socks-password", source.Outbounds[0].Socks5.Password)
	require.Equal(t, "bob-password", source.Inbounds[0].Users[0].Password)
	data := string(marshalReport(result))
	for _, secret := range []string{"session-secret", "hash-value", "alice", "socks-password",
		"http-password", "hy-password", "obfs-password", "CA-DATA", "KEY-DATA", "vpn-password", "otp-secret", "PRIVATE",
		"SHARED", "bob-password", "tls-key", "ca-key", "server-key", "client-key", "crypt-key",
		"inbound-otp", "old"} {
		require.NotContains(t, data, secret)
	}
	require.Equal(t, "remote vpn.test 1194\n<ca>\n<redacted>\n</ca>\n<key>\n<redacted>\n</key>\n"+
		"<a>\nx\n</b>\n", result.Outbounds[3].OpenVPN.Config)
	require.Equal(t, "[Interface]\nPrivateKey = <redacted>\nAddress = 10.0.0.2/32\n[Peer]\n"+
		"presharedkey=<redacted>\nEndpoint = 192.0.2.1:51820\n", result.Outbounds[4].AmneziaWG.Config)
	require.Equal(t, "", result.Outbounds[1].HTTP.Username)
	require.Equal(t, "", result.Outbounds[3].OpenVPN.KeyPassword)
	require.Equal(t, "admin", result.Users[0].Name)
	require.Equal(t, "bob", result.Inbounds[0].Users[0].Name)
	require.Empty(t, result.Endpoints)
}

func TestMaskRouter_Secrets(t *testing.T) {
	require.Equal(t, "router configuration does not exist\n", string(maskRouter(nil)))
	require.Contains(t, string(maskRouter([]byte("{"))), "failed to parse router configuration")
	data := string(maskRouter([]byte(`{"secret":"s1","proxies":[{"name":"p","password":"p1",` +
		`"port":1}],"listeners":[{"users":[{"username":"u1","password":""}]}],` +
		`"hosts":{"a.test":["192.0.2.1"]}}`)))
	require.NotContains(t, data, "s1")
	require.NotContains(t, data, "p1")
	require.NotContains(t, data, "u1")
	require.Contains(t, data, `"name": "p"`)
	require.Contains(t, data, `"password": ""`)
	require.Contains(t, data, `"secret": "<redacted>"`)
	require.Contains(t, data, "192.0.2.1")
	require.Contains(t, string(marshalReport(make(chan int))), "failed to encode report data")
}

func TestNew_Problems(t *testing.T) {
	directory := t.TempDir()
	blocker := filepath.Join(directory, "file")
	require.NoError(t, os.WriteFile(blocker, []byte("x"), 0o600))
	_, err := New(Options{ConfigPath: filepath.Join(blocker, "config"), Logf: t.Logf})
	require.ErrorContains(t, err, "server.New failed: config.Open failed")
	{
		t.Setenv("PROXIMITY_ADMIN_PASSWORD", "secret123")
		_, err := New(Options{ConfigPath: filepath.Join(directory, "config"),
			RunPath: filepath.Join(directory, "run"), Tools: link.Tools{IP: blocker + "-missing"},
			Logf: t.Logf})
		require.ErrorContains(t, err, "ip tool does not exist")
	}
}

func TestNew_RouterState(t *testing.T) {
	server := makeServer(t)
	path := filepath.Join(server.options.ConfigPath, routerStateName)
	saved := func() string {
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		return string(data)
	}
	reopen := func() *Server {
		result, err := New(server.options)
		require.NoError(t, err)
		t.Cleanup(result.manager.Close)
		return result
	}
	autostart := func(enabled bool) {
		require.NoError(t, server.store.Update(func(config *config.Config) error {
			config.Settings.Autostart = enabled
			return nil
		}))
	}
	require.True(t, server.active())
	require.JSONEq(t, `{"running":true}`, saved())
	require.NoError(t, os.WriteFile(path, []byte(`{"running":false}`), 0o600))
	require.False(t, reopen().active())
	require.JSONEq(t, `{"running":false}`, saved())
	require.NoError(t, os.WriteFile(path, []byte(`{"running":true}`), 0o600))
	autostart(false)
	require.False(t, reopen().active())
	require.JSONEq(t, `{"running":false}`, saved())
	autostart(true)
	require.False(t, reopen().active())
	require.NoError(t, os.WriteFile(path, []byte(`{"running":true}`), 0o600))
	require.True(t, reopen().active())
	require.NoError(t, os.WriteFile(path, []byte("{"), 0o600))
	require.True(t, reopen().active())
	require.JSONEq(t, `{"running":true}`, saved())
	{
		require.NoError(t, os.Remove(path))
		require.True(t, reopen().active())
		require.NoError(t, os.Remove(path))
		require.NoError(t, os.MkdirAll(filepath.Join(path, "blocked"), 0o700))
		_, err := New(server.options)
		require.ErrorContains(t, err, "server.New failed: failed to save router state")
	}
}

func TestRun_Shutdown(t *testing.T) {
	server := makeServer(t)
	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan error, 1)
	go func() {
		finished <- server.Run(ctx)
	}()
	require.Eventually(t, func() bool {
		_, failure := server.problems()
		return strings.Contains(failure, "failed to check router configuration")
	}, 10*time.Second, 20*time.Millisecond)
	cancel()
	require.NoError(t, <-finished)
	{
		server := makeServer(t)
		server.options.Listen = "256.0.0.1:99999"
		require.ErrorContains(t, server.Run(context.Background()), "failed to serve")
	}
}

func TestRun_TLS(t *testing.T) {
	server := makeServer(t)
	certificate, _, err := loadCertificate(Options{ConfigPath: t.TempDir(), TLS: true})
	require.NoError(t, err)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	server.options.Listen, server.tls = listener.Addr().String(), certificate
	require.NoError(t, listener.Close())
	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan error, 1)
	go func() {
		finished <- server.Run(ctx)
	}()
	client := http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	base := "https://" + server.options.Listen
	require.Eventually(t, func() bool {
		response, err := client.Get(base + "/api/session")
		if err != nil {
			return false
		}
		response.Body.Close()
		return response.StatusCode == http.StatusOK
	}, 10*time.Second, 20*time.Millisecond)
	{
		request, err := http.NewRequest(http.MethodPost, base+"/api/login",
			strings.NewReader(`{"username":"admin","password":"secret123"}`))
		require.NoError(t, err)
		request.Header.Set("X-Requested-With", "test")
		response, err := client.Do(request)
		require.NoError(t, err)
		response.Body.Close()
		require.Equal(t, http.StatusOK, response.StatusCode)
		require.Len(t, response.Cookies(), 1)
		require.True(t, response.Cookies()[0].Secure)
		require.True(t, response.Cookies()[0].HttpOnly)
	}
	{
		_, _, cookie := call(t, server, nil, http.MethodPost, "/api/login",
			loginRequest{Username: "admin", Password: "secret123"})
		require.False(t, cookie.Secure)
	}
	cancel()
	require.NoError(t, <-finished)
}

func TestServer_Access(t *testing.T) {
	server := makeServer(t)
	code, body, _ := call(t, server, nil, http.MethodGet, "/api/session", nil)
	require.Equal(t, http.StatusOK, code)
	require.Equal(t, map[string]any{"user": "", "role": "anonymous", "level": 0.0,
		"version": "test", "anonymous_dashboard": true, "setup": false, "host_network": false},
		body)
	code, body, _ = call(t, server, nil, http.MethodGet, "/api/outbounds", nil)
	require.Equal(t, http.StatusUnauthorized, code)
	require.Equal(t, "authentication required", body["error"])
	{
		request := httptest.NewRequest(http.MethodPost, "/api/logout", nil)
		recorder := httptest.NewRecorder()
		server.mux.ServeHTTP(recorder, request)
		require.Equal(t, http.StatusForbidden, recorder.Code)
		require.Contains(t, recorder.Body.String(), "request header does not exist")
		require.NotEmpty(t, recorder.Header().Get("X-Proximity-Time"))
	}
	{
		code, body, cookie := call(t, server, nil, http.MethodPost, "/api/login",
			loginRequest{Username: "admin", Password: "wrong"})
		require.Equal(t, http.StatusUnauthorized, code)
		require.Equal(t, "invalid user name or password", body["error"])
		require.Nil(t, cookie)
		code, _, _ = call(t, server, nil, http.MethodPost, "/api/login", "text")
		require.Equal(t, http.StatusBadRequest, code)
	}
	admin := login(t, server, "admin", "secret123")
	{
		code, body, _ := call(t, server, admin, http.MethodGet, "/api/session", nil)
		require.Equal(t, http.StatusOK, code)
		require.Equal(t, "administrator", body["role"])
		require.Equal(t, 3.0, body["level"])
		code, _, _ = call(t, server, admin, http.MethodPost, "/api/users",
			userRequest{Name: "viewer", Role: config.RoleUser, Password: "viewer123", Confirm: "viewer123"})
		require.Equal(t, http.StatusOK, code)
		code, body, _ = call(t, server, admin, http.MethodPost, "/api/users",
			userRequest{Name: "viewer", Role: config.RoleUser, Password: "viewer123", Confirm: "viewer123"})
		require.Equal(t, http.StatusBadRequest, code)
		require.Equal(t, "user 'viewer' already exists", body["error"])
		code, _, _ = call(t, server, admin, http.MethodPost, "/api/users",
			userRequest{Name: "short", Role: config.RoleUser, Password: "1", Confirm: "1"})
		require.Equal(t, http.StatusBadRequest, code)
		code, body, _ = call(t, server, admin, http.MethodGet, "/api/users", nil)
		require.Equal(t, http.StatusOK, code)
		require.Equal(t, []any{map[string]any{"name": "admin", "role": "administrator"},
			map[string]any{"name": "viewer", "role": "user"}}, body["list"])
		code, body, _ = call(t, server, admin, http.MethodPut, "/api/users/admin",
			userRequest{Role: config.RoleUser})
		require.Equal(t, "own role cannot be changed", body["error"])
		code, body, _ = call(t, server, admin, http.MethodDelete, "/api/users/admin", nil)
		require.Equal(t, "own account cannot be removed", body["error"])
		require.Equal(t, http.StatusBadRequest, code)
	}
	viewer := login(t, server, "viewer", "viewer123")
	{
		code, body, _ := call(t, server, viewer, http.MethodPost, "/api/outbounds",
			config.Outbound{Type: config.TypeHost})
		require.Equal(t, http.StatusForbidden, code)
		require.Equal(t, "access denied for role 'user'", body["error"])
		code, _, _ = call(t, server, viewer, http.MethodGet, "/api/users", nil)
		require.Equal(t, http.StatusForbidden, code)
		code, body, _ = call(t, server, viewer, http.MethodPost, "/api/password",
			passwordRequest{Current: "wrong", Password: "viewer456", Confirm: "viewer456"})
		require.Equal(t, "current password is invalid", body["error"])
		require.Equal(t, http.StatusBadRequest, code)
		code, _, _ = call(t, server, viewer, http.MethodPost, "/api/password",
			passwordRequest{Current: "viewer123", Password: "1", Confirm: "1"})
		require.Equal(t, http.StatusBadRequest, code)
		code, _, cleared := call(t, server, viewer, http.MethodPost, "/api/password",
			passwordRequest{Current: "viewer123", Password: "viewer456", Confirm: "viewer456"})
		require.Equal(t, http.StatusOK, code)
		require.Equal(t, -1, cleared.MaxAge)
		code, body, _ = call(t, server, viewer, http.MethodGet, "/api/session", nil)
		require.Equal(t, http.StatusOK, code)
		require.Equal(t, "anonymous", body["role"])
		viewer = login(t, server, "viewer", "viewer456")
	}
	{
		code, _, _ := call(t, server, admin, http.MethodPut, "/api/users/viewer",
			userRequest{Role: config.RoleOperator, Password: "viewer789", Confirm: "viewer789"})
		require.Equal(t, http.StatusOK, code)
		code, _, _ = call(t, server, admin, http.MethodPut, "/api/users/viewer",
			userRequest{Password: "1", Confirm: "1"})
		require.Equal(t, http.StatusBadRequest, code)
		code, _, _ = call(t, server, viewer, http.MethodGet, "/api/outbounds", nil)
		require.Equal(t, http.StatusUnauthorized, code)
		operator := login(t, server, "viewer", "viewer789")
		code, _, _ = call(t, server, operator, http.MethodPost, "/api/outbounds",
			config.Outbound{Type: config.TypeHost, Enabled: true})
		require.Equal(t, http.StatusOK, code)
		code, _, _ = call(t, server, operator, http.MethodPut, "/api/settings", config.Settings{})
		require.Equal(t, http.StatusForbidden, code)
		code, _, _ = call(t, server, admin, http.MethodDelete, "/api/users/viewer", nil)
		require.Equal(t, http.StatusOK, code)
		code, _, _ = call(t, server, operator, http.MethodGet, "/api/outbounds", nil)
		require.Equal(t, http.StatusUnauthorized, code)
	}
	{
		settings := server.store.Snapshot().Settings
		settings.AnonymousDashboard = false
		code, _, _ := call(t, server, admin, http.MethodPut, "/api/settings", settings)
		require.Equal(t, http.StatusOK, code)
		code, body, _ := call(t, server, admin, http.MethodGet, "/api/settings", nil)
		require.Equal(t, http.StatusOK, code)
		require.Equal(t, false, body["anonymous_dashboard"])
		code, _, _ = call(t, server, nil, http.MethodGet, "/api/dashboard", nil)
		require.Equal(t, http.StatusUnauthorized, code)
		code, _, _ = call(t, server, nil, http.MethodGet, "/api/history", nil)
		require.Equal(t, http.StatusUnauthorized, code)
		code, body, _ = call(t, server, admin, http.MethodGet, "/api/history?since=1", nil)
		require.Equal(t, http.StatusOK, code)
		require.Equal(t, []any{}, body["samples"])
		settings.LogLevel = "loud"
		code, body, _ = call(t, server, admin, http.MethodPut, "/api/settings", settings)
		require.Equal(t, http.StatusBadRequest, code)
		require.Contains(t, body["error"], "unexpected log level 'loud'")
		code, _, cleared := call(t, server, admin, http.MethodPost, "/api/logout", nil)
		require.Equal(t, http.StatusOK, code)
		require.Equal(t, -1, cleared.MaxAge)
	}
}

func TestServer_Backup(t *testing.T) {
	server := makeServer(t)
	admin := login(t, server, "admin", "secret123")
	code, _, _ := call(t, server, admin, http.MethodPost, "/api/outbounds", config.Outbound{
		Type: config.TypeSocks5, Enabled: true, Socks5: &config.Socks5Options{Server: "10.0.0.1",
			Port: 1080, Password: "pass"}})
	require.Equal(t, http.StatusOK, code)
	code, _, _ = call(t, server, admin, http.MethodPost, "/api/routes", config.Route{
		Directive: "DOMAIN", Target: "SOCKS5 1", Enabled: true, Params: []string{"a.test"}})
	require.Equal(t, http.StatusOK, code)
	code, _, _ = call(t, server, admin, http.MethodPost, "/api/users",
		userRequest{Name: "operator", Role: config.RoleOperator, Password: "operator1",
			Confirm: "operator1"})
	require.Equal(t, http.StatusOK, code)
	code, _, _ = call(t, server, admin, http.MethodPost, "/api/users",
		userRequest{Name: "viewer", Role: config.RoleUser, Password: "viewer123",
			Confirm: "viewer123"})
	require.Equal(t, http.StatusOK, code)
	code, _, _ = call(t, server, admin, http.MethodPost, "/api/inbounds", config.Inbound{
		Type: config.TypeSocks5, Enabled: true, Outbound: "SOCKS5 1", Anonymous: true})
	require.Equal(t, http.StatusOK, code)
	code, exported, _ := call(t, server, admin, http.MethodGet, "/api/backup", nil)
	require.Equal(t, http.StatusOK, code)
	require.Equal(t, config.BackupFormat, exported["format"])
	require.Equal(t, 12.0, exported["version"])
	require.Len(t, exported["inbounds"], 1)
	require.Len(t, exported["outbounds"], 1)
	require.Len(t, exported["routes"], 1)
	require.NotContains(t, exported, "users")
	require.NotContains(t, exported, "secret")
	{
		viewer := login(t, server, "viewer", "viewer123")
		code, _, _ := call(t, server, viewer, http.MethodGet, "/api/backup", nil)
		require.Equal(t, http.StatusForbidden, code)
		code, _, _ = call(t, server, viewer, http.MethodPost, "/api/backup", exported)
		require.Equal(t, http.StatusForbidden, code)
		code, _, _ = call(t, server, nil, http.MethodGet, "/api/backup", nil)
		require.Equal(t, http.StatusUnauthorized, code)
	}
	{
		code, _, _ := call(t, server, admin, http.MethodDelete, "/api/outbounds/SOCKS5%201", nil)
		require.Equal(t, http.StatusOK, code)
		require.Empty(t, server.store.Snapshot().Outbounds)
		code, _, _ = call(t, server, admin, http.MethodDelete, "/api/inbounds/SOCKS5%201", nil)
		require.Equal(t, http.StatusOK, code)
		require.Empty(t, server.store.Snapshot().Inbounds)
		settings := exported["settings"].(map[string]any)
		settings["mixed_port"], settings["log_level"] = 7000.0, "debug"
		operator := login(t, server, "operator", "operator1")
		code, body, _ := call(t, server, operator, http.MethodPost, "/api/backup", exported)
		require.Equal(t, http.StatusOK, code, body)
		require.Equal(t, map[string]any{"outbounds": 1.0, "fallbacks": 0.0, "routes": 1.0,
			"inbounds": 1.0}, body)
		snapshot := server.store.Snapshot()
		require.Equal(t, "SOCKS5 1", snapshot.Inbounds[0].Outbound)
		require.Equal(t, "SOCKS5 1", snapshot.Outbounds[0].ID)
		require.Equal(t, "pass", snapshot.Outbounds[0].Socks5.Password)
		require.Equal(t, "SOCKS5 1", snapshot.Routes[0].Target)
		require.Equal(t, 7899, snapshot.Settings.MixedPort)
		require.Len(t, snapshot.Users, 3)
		code, _, _ = call(t, server, admin, http.MethodPost, "/api/backup", exported)
		require.Equal(t, http.StatusOK, code)
		snapshot = server.store.Snapshot()
		require.Equal(t, 7000, snapshot.Settings.MixedPort)
		require.Equal(t, "debug", snapshot.Settings.LogLevel)
		require.Len(t, snapshot.Users, 3)
	}
	{
		exported["format"] = "other"
		code, body, _ := call(t, server, admin, http.MethodPost, "/api/backup", exported)
		require.Equal(t, http.StatusBadRequest, code)
		require.Equal(t, "failed to import backup: unexpected backup format 'other'", body["error"])
		exported["format"] = config.BackupFormat
		exported["fallbacks"] = []any{map[string]any{"id": "Chain", "outbounds": []any{"missing"}}}
		code, body, _ = call(t, server, admin, http.MethodPost, "/api/backup", exported)
		require.Equal(t, http.StatusBadRequest, code)
		require.Equal(t, "failed to import backup: failed to check fallback 'Chain': "+
			"outbound 'missing' does not exist", body["error"])
		code, _, _ = call(t, server, admin, http.MethodPost, "/api/backup", 5)
		require.Equal(t, http.StatusBadRequest, code)
		require.Equal(t, "SOCKS5 1", server.store.Snapshot().Routes[0].Target)
	}
}

func TestServer_ClearConfiguration(t *testing.T) {
	server := makeServer(t)
	admin := login(t, server, "admin", "secret123")
	code, _, _ := call(t, server, admin, http.MethodPost, "/api/outbounds", config.Outbound{
		Type: config.TypeSocks5, Enabled: true, Socks5: &config.Socks5Options{Server: "10.0.0.1",
			Port: 1080}})
	require.Equal(t, http.StatusOK, code)
	code, _, _ = call(t, server, admin, http.MethodPost, "/api/routes", config.Route{
		Directive: "DOMAIN", Target: "SOCKS5 1", Enabled: true, Params: []string{"a.test"}})
	require.Equal(t, http.StatusOK, code)
	code, _, _ = call(t, server, admin, http.MethodPost, "/api/inbounds", config.Inbound{
		Type: config.TypeSocks5, Enabled: true, Outbound: "SOCKS5 1", Anonymous: true})
	require.Equal(t, http.StatusOK, code)
	code, _, _ = call(t, server, admin, http.MethodPost, "/api/users",
		userRequest{Name: "operator", Role: config.RoleOperator, Password: "operator1",
			Confirm: "operator1"})
	require.Equal(t, http.StatusOK, code)
	require.NoError(t, server.store.Update(func(config *config.Config) error {
		config.Settings.MixedPort, config.Settings.DefaultTarget = 7000, "SOCKS5 1"
		return nil
	}))
	server.tracker.UpdateHits(1, []string{"route"}, []router.Rule{{Index: 0,
		Extra: router.RuleExtra{HitCount: 3}}})
	require.NotEmpty(t, server.tracker.Hits())
	before := server.store.Snapshot()
	{
		operator := login(t, server, "operator", "operator1")
		code, _, _ := call(t, server, operator, http.MethodDelete, "/api/configuration", nil)
		require.Equal(t, http.StatusForbidden, code)
		code, _, _ = call(t, server, nil, http.MethodDelete, "/api/configuration", nil)
		require.Equal(t, http.StatusUnauthorized, code)
	}
	{
		path := filepath.Join(server.options.ConfigPath, "proximity.json")
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		require.NoError(t, os.Remove(path))
		require.NoError(t, os.MkdirAll(filepath.Join(path, "folder"), 0o700))
		code, body, _ := call(t, server, admin, http.MethodDelete, "/api/configuration", nil)
		require.Equal(t, http.StatusBadRequest, code)
		require.Contains(t, body["error"], "failed to clear configuration")
		require.Equal(t, before, server.store.Snapshot())
		require.NoError(t, os.RemoveAll(path))
		require.NoError(t, os.WriteFile(path, data, 0o600))
	}
	report := filepath.Join(server.options.ConfigPath, "proximity.problems.json")
	{
		require.NoError(t, os.MkdirAll(filepath.Join(report, "folder"), 0o700))
		code, body, _ := call(t, server, admin, http.MethodDelete, "/api/configuration", nil)
		require.Equal(t, http.StatusBadRequest, code)
		require.Contains(t, body["error"], "failed to clear configuration problems")
		require.NotEmpty(t, server.tracker.Hits())
		require.NoError(t, os.RemoveAll(report))
	}
	require.NoError(t, os.WriteFile(report, []byte("{}"), 0o600))
	code, body, _ := call(t, server, admin, http.MethodDelete, "/api/configuration", nil)
	require.Equal(t, http.StatusOK, code)
	require.Equal(t, map[string]any{"ok": true}, body)
	expected := config.Default()
	expected.Users, expected.Secret = before.Users, before.Secret
	require.Equal(t, expected, server.store.Snapshot())
	require.Len(t, before.Users, 2)
	require.Empty(t, server.tracker.Hits())
	require.NoFileExists(t, report)
	code, _, _ = call(t, server, admin, http.MethodGet, "/api/backup", nil)
	require.Equal(t, http.StatusOK, code)
	login(t, server, "operator", "operator1")
}

func TestServer_ClearLog(t *testing.T) {
	server := makeServer(t)
	admin := login(t, server, "admin", "secret123")
	code, body, _ := call(t, server, admin, http.MethodPost, "/api/users",
		userRequest{Name: "viewer", Password: "viewer123", Confirm: "viewer123",
			Role: config.RoleUser})
	require.Equal(t, http.StatusOK, code, body)
	viewer := login(t, server, "viewer", "viewer123")
	code, body, _ = call(t, server, admin, http.MethodPost, "/api/outbounds",
		config.Outbound{Type: config.TypeHost, Enabled: true, Autostart: true})
	require.Equal(t, http.StatusOK, code, body)
	code, body, _ = call(t, server, admin, http.MethodPost, "/api/inbounds",
		map[string]any{"type": config.TypeSocks5, "enabled": true, "anonymous": true})
	require.Equal(t, http.StatusOK, code, body)
	server.synchronize()
	for _, path := range []string{"/api/outbounds/HOST%201", "/api/inbounds/SOCKS5%201"} {
		code, body, _ = call(t, server, admin, http.MethodPost, path+"/stop", nil)
		require.Equal(t, http.StatusOK, code, body)
		code, body, _ = call(t, server, admin, http.MethodGet, path+"/log", nil)
		require.Equal(t, http.StatusOK, code)
		require.NotEmpty(t, body["lines"], path)
		code, _, _ = call(t, server, viewer, http.MethodDelete, path+"/log", nil)
		require.Equal(t, http.StatusForbidden, code)
		code, body, _ = call(t, server, admin, http.MethodDelete, path+"/log", nil)
		require.Equal(t, http.StatusOK, code, body)
		require.Equal(t, true, body["ok"])
		code, body, _ = call(t, server, admin, http.MethodGet, path+"/log", nil)
		require.Equal(t, http.StatusOK, code)
		require.Equal(t, []any{}, body["lines"], path)
	}
	{
		code, body, _ := call(t, server, admin, http.MethodDelete, "/api/outbounds/missing/log", nil)
		require.Equal(t, http.StatusNotFound, code)
		require.Equal(t, "outbound 'missing' does not exist", body["error"])
		code, body, _ = call(t, server, admin, http.MethodDelete, "/api/inbounds/missing/log", nil)
		require.Equal(t, http.StatusNotFound, code)
		require.Equal(t, "inbound 'missing' does not exist", body["error"])
		code, body, _ = call(t, server, admin, http.MethodGet, "/api/settings", nil)
		require.Equal(t, http.StatusOK, code)
		require.Equal(t, true, body["clear_log_on_restart"])
	}
}

func TestServer_DNS(t *testing.T) {
	server := makeServer(t)
	admin := login(t, server, "admin", "secret123")
	for _, outbound := range []config.Outbound{
		{Type: config.TypeSocks5, Enabled: true, Autostart: true, Socks5: &config.Socks5Options{
			Server: "127.0.0.1", Port: 1}, DNS: config.DNSOptions{Servers: []string{"8.8.8.8",
			"tls://1.1.1.1"}}},
		{Type: config.TypeHost, Enabled: true, Autostart: true, DNS: config.DNSOptions{
			Servers: []string{"9.9.9.9"}, Exit: "SOCKS5 1"}},
		{Type: config.TypeHost, Enabled: true, Autostart: true}} {
		code, body, _ := call(t, server, admin, http.MethodPost, "/api/outbounds", outbound)
		require.Equal(t, http.StatusOK, code, body)
	}
	{
		code, body, _ := call(t, server, admin, http.MethodPost, "/api/outbounds", config.Outbound{
			Type: config.TypeHost, DNS: config.DNSOptions{Exit: "missing"}})
		require.Equal(t, http.StatusBadRequest, code)
		require.Equal(t, "DNS exit 'missing' does not exist", body["error"])
		code, body, _ = call(t, server, admin, http.MethodPost, "/api/outbounds", config.Outbound{
			Type: config.TypeHost, DNS: config.DNSOptions{Servers: []string{"dns.example.com"}}})
		require.Equal(t, http.StatusBadRequest, code)
		require.Contains(t, body["error"], "invalid DNS server 'dns.example.com'")
	}
	{
		code, body, _ := call(t, server, admin, http.MethodGet, "/api/outbounds", nil)
		require.Equal(t, http.StatusOK, code)
		views := body["outbounds"].([]any)
		require.Equal(t, []any{"tcp://8.8.8.8#SOCKS5 1", "tls://1.1.1.1#SOCKS5 1"},
			views[0].(map[string]any)["resolvers"])
		require.Equal(t, []any{"tcp://9.9.9.9#SOCKS5 1"}, views[1].(map[string]any)["resolvers"])
		require.Equal(t, []any{}, views[2].(map[string]any)["resolvers"])
		require.Equal(t, map[string]any{"servers": []any{"9.9.9.9"}, "exit": "SOCKS5 1"},
			views[1].(map[string]any)["dns"])
		code, body, _ = call(t, server, nil, http.MethodGet, "/api/dashboard", nil)
		require.Equal(t, http.StatusOK, code)
		require.Equal(t, []any{}, body["outbounds"].([]any)[0].(map[string]any)["resolvers"])
	}
	{
		code, settings, _ := call(t, server, admin, http.MethodGet, "/api/settings", nil)
		require.Equal(t, http.StatusOK, code)
		require.Equal(t, map[string]any{"servers": []any{}, "exit": config.ViaHost}, settings["dns"])
		settings["dns"] = config.DNSOptions{Servers: []string{"1.1.1.1"}, Exit: "missing"}
		code, body, _ := call(t, server, admin, http.MethodPut, "/api/settings", settings)
		require.Equal(t, http.StatusBadRequest, code)
		require.Equal(t, "DNS exit 'missing' does not exist", body["error"])
		settings["dns"] = config.DNSOptions{Servers: []string{"1.1.1.1"}, Exit: "HOST 2"}
		code, body, _ = call(t, server, admin, http.MethodPut, "/api/settings", settings)
		require.Equal(t, http.StatusOK, code, body)
		code, body, _ = call(t, server, admin, http.MethodDelete, "/api/outbounds/HOST%202", nil)
		require.Equal(t, http.StatusOK, code, body)
		require.Equal(t, config.DNSOptions{Servers: []string{"1.1.1.1"}, Exit: config.ViaHost},
			server.store.Snapshot().Settings.DNS)
	}
	{
		addresses, err := server.resolve(context.Background(), "localhost")
		require.NoError(t, err)
		require.Contains(t, addresses, "127.0.0.1")
		offset, err := server.queryTime(context.Background(), "127.0.0.1:1", 0)
		require.ErrorContains(t, err, "NTP server '127.0.0.1:1'")
		require.Zero(t, offset)
		limited, stop := context.WithTimeout(context.Background(), 2*time.Second)
		defer stop()
		_, err = server.queryTime(limited, "localhost:1", 0)
		require.ErrorContains(t, err, "failed to query NTP server 'localhost:1'")
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err = server.queryTime(ctx, "name.invalid", 0)
		require.ErrorContains(t, err, "failed to resolve NTP server 'name.invalid'")
		_, err = (&Server{}).queryTime(ctx, "127.0.0.1:1", 0)
		require.Error(t, err)
	}
}

func TestServer_Hits(t *testing.T) {
	server := makeServer(t)
	admin := login(t, server, "admin", "secret123")
	code, body, _ := call(t, server, admin, http.MethodPost, "/api/users",
		userRequest{Name: "viewer", Password: "viewer123", Confirm: "viewer123",
			Role: config.RoleUser})
	require.Equal(t, http.StatusOK, code, body)
	viewer := login(t, server, "viewer", "viewer123")
	for _, domain := range []string{"one.test", "two.test"} {
		code, body, _ = call(t, server, admin, http.MethodPost, "/api/routes", config.Route{
			Directive: "DOMAIN", Target: config.TargetDirect, Enabled: true,
			Params: []string{domain}})
		require.Equal(t, http.StatusOK, code, body)
	}
	server.synchronize()
	require.Nil(t, server.layout.Origins)
	server.mutex.Lock()
	server.running = false
	server.mutex.Unlock()
	server.synchronize()
	routes, origins := server.store.Snapshot().Routes, server.layout.Origins
	require.Equal(t, []string{"", "", "", routes[0].Key, routes[1].Key, router.OriginDefault},
		origins)
	require.Equal(t, map[string]string{config.TargetDirect: "probe0"}, server.layout.Probe)
	server.countHits()
	require.Empty(t, server.tracker.Hits())
	at := time.Unix(1700000000, 0)
	server.tracker.UpdateHits(1, origins, []router.Rule{
		{Extra: router.RuleExtra{HitCount: 7, HitAt: at}}, {}, {},
		{Extra: router.RuleExtra{HitCount: 4, HitAt: at}}, {},
		{Extra: router.RuleExtra{HitCount: 1, HitAt: at}}})
	code, body, _ = call(t, server, viewer, http.MethodGet, "/api/routes", nil)
	require.Equal(t, http.StatusOK, code)
	require.Equal(t, map[string]any{routes[0].Key: map[string]any{"count": 4.0,
		"last": float64(at.Unix())}, router.OriginDefault: map[string]any{"count": 1.0,
		"last": float64(at.Unix())}}, body["hits"])
	code, _, _ = call(t, server, viewer, http.MethodDelete, "/api/routes/hits", nil)
	require.Equal(t, http.StatusForbidden, code)
	code, body, _ = call(t, server, admin, http.MethodDelete, "/api/routes/"+routes[0].Key, nil)
	require.Equal(t, http.StatusOK, code, body)
	server.synchronize()
	require.Equal(t, map[string]router.Hit{router.OriginDefault: {Count: 1, Last: at.Unix()}},
		server.tracker.Hits())
	code, body, _ = call(t, server, admin, http.MethodDelete, "/api/routes/hits", nil)
	require.Equal(t, http.StatusOK, code, body)
	code, body, _ = call(t, server, admin, http.MethodGet, "/api/routes", nil)
	require.Equal(t, http.StatusOK, code)
	require.Equal(t, map[string]any{}, body["hits"])
	require.Equal(t, map[string]any{}, body["shadowed"])
	code, body, _ = call(t, server, admin, http.MethodPost, "/api/routes", config.Route{
		Directive: "DOMAIN", Target: config.TargetDirect, Enabled: true,
		Params: []string{"two.test"}})
	require.Equal(t, http.StatusOK, code, body)
	server.synchronize()
	code, body, _ = call(t, server, viewer, http.MethodGet, "/api/routes", nil)
	require.Equal(t, http.StatusOK, code)
	routes = server.store.Snapshot().Routes
	require.Equal(t, map[string]any{routes[1].Key: routes[0].Key}, body["shadowed"])
}

func TestServer_HostCheck(t *testing.T) {
	server := makeServer(t)
	messages := make(chan string, 16)
	server.options.Logf = func(format string, arguments ...any) {
		messages <- fmt.Sprintf(format, arguments...)
	}
	answering, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)
	t.Cleanup(func() { answering.Close() })
	go func() {
		buffer := make([]byte, 512)
		for {
			count, peer, err := answering.ReadFromUDP(buffer)
			if err != nil {
				return
			}
			buffer[2], buffer[3] = buffer[2]|0x80, 3
			_, _ = answering.WriteToUDP(buffer[:count], peer)
		}
	}()
	closed, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)
	silent := closed.LocalAddr().String()
	require.NoError(t, closed.Close())
	direct := tools.DirectTransport()
	{
		server.checkHost(direct, []string{answering.LocalAddr().String(), silent}, "")
		warnings, _ := server.problems()
		require.Empty(t, warnings)
		require.Empty(t, messages)
	}
	{
		server.checkHost(direct, []string{silent}, "")
		warnings, _ := server.problems()
		require.Len(t, warnings, 1)
		require.Contains(t, warnings[0], "DNS servers of the host do not answer ("+silent+")")
		require.Contains(t, <-messages, "; failed to ask DNS server '"+silent+"'")
		server.checkHost(direct, []string{silent}, "")
		require.Empty(t, messages)
	}
	{
		server.checkHost(direct, nil, "")
		warnings, _ := server.problems()
		require.Empty(t, warnings)
		require.Equal(t, "DNS servers of the host: the warning is cleared", <-messages)
	}
	server.mutex.Lock()
	server.running, server.system = true, []string{"192.0.2.53"}
	server.source = "/etc/resolv.conf"
	server.layout.Probe = map[string]string{}
	server.probe.port = 1
	server.mutex.Unlock()
	{
		server.warnHost("stale", nil)
		<-messages
		server.watchHost()
		require.Equal(t, "DNS servers of the host: the warning is cleared", <-messages)
	}
	server.options.HostNetwork = true
	{
		server.warnHost("stale", nil)
		<-messages
		server.watchHost()
		require.Equal(t, "DNS servers of the host: the warning is cleared", <-messages)
	}
	server.mutex.Lock()
	server.layout.Probe = map[string]string{config.TargetDirect: "probe1"}
	server.mutex.Unlock()
	{
		server.watchHost()
		require.Contains(t, <-messages, "DNS servers of the host do not answer (192.0.2.53:53 from "+
			"/etc/resolv.conf)")
		require.Eventually(t, func() bool { return !server.checking.Load() }, 5*time.Second,
			10*time.Millisecond)
	}
	{
		server.checking.Store(true)
		server.watchHost()
		server.checking.Store(false)
		require.Empty(t, messages)
	}
	{
		require.NoError(t, server.store.Update(func(config *config.Config) error {
			config.Settings.DNS.Servers = []string{"192.0.2.1"}
			return nil
		}))
		server.watchHost()
		require.Equal(t, "DNS servers of the host: the warning is cleared", <-messages)
	}
}

func TestServer_RefreshNames(t *testing.T) {
	server := makeServer(t)
	server.refreshNames()
	require.False(t, server.naming)
	server.mutex.Lock()
	server.names = []string{"localhost"}
	server.mutex.Unlock()
	server.refreshNames()
	require.Eventually(t, func() bool {
		server.mutex.Lock()
		defer server.mutex.Unlock()
		return !server.naming && len(server.dnsHosts["localhost"]) != 0
	}, 5*time.Second, 10*time.Millisecond)
	server.mutex.Lock()
	server.naming, server.dnsHosts = true, map[string][]string{}
	server.mutex.Unlock()
	server.refreshNames()
	time.Sleep(50 * time.Millisecond)
	require.Empty(t, server.dnsHosts)
}

func TestServer_ResolveNames(t *testing.T) {
	server := makeServer(t)
	server.resolveNames([]string{"localhost"})
	local := server.dnsHosts["localhost"]
	require.Equal(t, "127.0.0.1", local[0])
	require.False(t, server.naming)
	server.dnsHosts["gone.invalid"] = []string{"192.0.2.53"}
	server.resolveNames([]string{"localhost", "gone.invalid", "never.invalid"})
	require.Equal(t, map[string][]string{"localhost": local, "gone.invalid": {"192.0.2.53"}},
		server.dnsHosts)
	server.resolveNames(nil)
	require.Empty(t, server.dnsHosts)
}

func TestServer_Inbounds(t *testing.T) {
	server := makeServer(t)
	admin := login(t, server, "admin", "secret123")
	code, _, _ := call(t, server, admin, http.MethodPost, "/api/users",
		userRequest{Name: "viewer", Role: config.RoleUser, Password: "viewer123",
			Confirm: "viewer123"})
	require.Equal(t, http.StatusOK, code)
	viewer := login(t, server, "viewer", "viewer123")
	code, body, _ := call(t, server, admin, http.MethodPost, "/api/inbounds", config.Inbound{
		Type: config.TypeSocks5, Enabled: true, Statistics: true,
		Users:  []config.InboundUser{{Enabled: true, Name: "alice", Password: "secret"}},
		Socks5: &config.Socks5Server{TLS: true}})
	require.Equal(t, http.StatusOK, code, body)
	require.Equal(t, "SOCKS5 1", body["id"])
	require.Equal(t, 7800.0, body["port"])
	require.Contains(t, body["socks5"].(map[string]any)["key"], "PRIVATE KEY")
	code, body, _ = call(t, server, admin, http.MethodPost, "/api/inbounds", config.Inbound{
		Type: config.TypeOpenVPN, Enabled: true, Outbound: config.ViaHost,
		Users: []config.InboundUser{{Enabled: true, Name: "bob", Password: "builder"}}})
	require.Equal(t, http.StatusOK, code, body)
	require.Equal(t, "OpenVPN 1", body["id"])
	require.Equal(t, 7801.0, body["port"])
	created := body["openvpn"].(map[string]any)
	require.Regexp(t, `^10\.(6[4-9]|[7-9]\d|1[0-8]\d|19[01])\.2\.0/24$`, created["network"])
	code, body, _ = call(t, server, admin, http.MethodPost, "/api/inbounds", config.Inbound{
		Type: config.TypeSocks5, Port: 7800})
	require.Equal(t, http.StatusBadRequest, code)
	require.Equal(t, "port (7800) is used by inbound 'SOCKS5 1'", body["error"])
	code, _, _ = call(t, server, admin, http.MethodPost, "/api/inbounds", "text")
	require.Equal(t, http.StatusBadRequest, code)
	code, _, _ = call(t, server, viewer, http.MethodPost, "/api/inbounds", config.Inbound{})
	require.Equal(t, http.StatusForbidden, code)
	{
		code, body, _ := call(t, server, admin, http.MethodGet, "/api/inbounds", nil)
		require.Equal(t, http.StatusOK, code)
		require.NotContains(t, body, "groups")
		require.Equal(t, []any{7800.0, 7898.0}, body["ports"])
		items := body["inbounds"].([]any)
		require.Len(t, items, 2)
		first, second := items[0].(map[string]any), items[1].(map[string]any)
		require.Equal(t, false, first["redacted"])
		require.Equal(t, "secret", first["users"].([]any)[0].(map[string]any)["password"])
		require.Equal(t, map[string]any{"state": "disabled", "message": "", "since": 0.0,
			"device": "", "address": "", "clients": []any{}}, first["status"])
		require.Contains(t, second["openvpn"].(map[string]any)["client_key"], "PRIVATE KEY")
		require.Equal(t, []any{}, first["outdated"])
		require.Equal(t, []any{}, second["outdated"])
		require.NoError(t, server.store.Update(func(config *config.Config) error {
			config.Inbounds[1].OpenVPN.Network, config.Inbounds[1].OpenVPN.MTU = "10.77.2.0/24", 1500
			return nil
		}))
		code, body, _ = call(t, server, admin, http.MethodGet, "/api/inbounds", nil)
		require.Equal(t, http.StatusOK, code)
		require.Equal(t, []any{"network", "mtu"},
			body["inbounds"].([]any)[1].(map[string]any)["outdated"])
		code, body, _ = call(t, server, viewer, http.MethodGet, "/api/inbounds", nil)
		require.Equal(t, http.StatusOK, code)
		items = body["inbounds"].([]any)
		first, second = items[0].(map[string]any), items[1].(map[string]any)
		require.Equal(t, true, first["redacted"])
		require.Empty(t, first["users"].([]any)[0].(map[string]any)["password"])
		require.Empty(t, first["socks5"].(map[string]any)["key"])
		require.NotEmpty(t, first["socks5"].(map[string]any)["certificate"])
		hidden := second["openvpn"].(map[string]any)
		require.Empty(t, hidden["ca_key"].(string)+hidden["key"].(string)+
			hidden["client_key"].(string)+hidden["tls_crypt"].(string)+hidden["otp_key"].(string))
		require.NotEmpty(t, hidden["ca_certificate"])
		require.NotEmpty(t, server.store.Snapshot().Inbounds[1].OpenVPN.ClientKey)
		code, _, _ = call(t, server, nil, http.MethodGet, "/api/inbounds", nil)
		require.Equal(t, http.StatusUnauthorized, code)
	}
	{
		query := "/api/inbounds/OpenVPN%201/config?host=vpn.example.com"
		code, body, _ := call(t, server, admin, http.MethodGet, query+"&user=bob", nil)
		require.Equal(t, http.StatusOK, code, body)
		require.Equal(t, "OpenVPN 1-bob.conf", body["file"])
		require.Contains(t, body["config"], "remote vpn.example.com 7801\n")
		require.Contains(t, body["config"], "\nauth-user-pass\n")
		require.NotContains(t, body["config"], "builder")
		code, body, _ = call(t, server, admin, http.MethodGet, query+"&user=bob&embed=true", nil)
		require.Equal(t, http.StatusOK, code)
		require.Contains(t, body["config"], "<auth-user-pass>\nbob\nbuilder\n</auth-user-pass>\n")
		code, body, _ = call(t, server, admin, http.MethodGet, query, nil)
		require.Equal(t, http.StatusBadRequest, code)
		require.Equal(t, "failed to export configuration: anonymous connections are not allowed",
			body["error"])
		code, body, _ = call(t, server, admin, http.MethodGet,
			"/api/inbounds/missing/config?user=bob", nil)
		require.Equal(t, http.StatusNotFound, code)
		require.Equal(t, "inbound 'missing' does not exist", body["error"])
		code, _, _ = call(t, server, viewer, http.MethodGet, query+"&user=bob", nil)
		require.Equal(t, http.StatusForbidden, code)
	}
	{
		code, body, _ := call(t, server, admin, http.MethodPost, "/api/inbounds/generate",
			generateRequest{Kind: config.MaterialAll})
		require.Equal(t, http.StatusOK, code, body)
		require.Len(t, body, 8)
		material := config.Material{CACertificate: body["ca_certificate"].(string),
			CAKey: body["ca_key"].(string)}
		code, body, _ = call(t, server, admin, http.MethodPost, "/api/inbounds/generate",
			generateRequest{Kind: config.MaterialClient, Material: material})
		require.Equal(t, http.StatusOK, code, body)
		require.Len(t, body, 2)
		require.Contains(t, body["client_certificate"], "BEGIN CERTIFICATE")
		code, body, _ = call(t, server, admin, http.MethodPost, "/api/inbounds/generate",
			generateRequest{Kind: "other"})
		require.Equal(t, http.StatusBadRequest, code)
		require.Equal(t, "unexpected material kind 'other'", body["error"])
		code, _, _ = call(t, server, admin, http.MethodPost, "/api/inbounds/generate", 5)
		require.Equal(t, http.StatusBadRequest, code)
	}
	{
		server.tracker.SetInbounds(server.store.Snapshot().Inbounds)
		server.tracker.UpdateInbounds(router.Connections{}, map[string][2]int64{"SOCKS5 1": {1, 2}})
		server.tracker.UpdateInbounds(router.Connections{}, map[string][2]int64{"SOCKS5 1": {11, 22}})
		current := server.store.Snapshot().Inbounds[0]
		current.ID, current.Anonymous = "Edge", true
		code, body, _ := call(t, server, admin, http.MethodPut, "/api/inbounds/SOCKS5%201", current)
		require.Equal(t, http.StatusOK, code, body)
		require.Equal(t, "Edge", body["id"])
		require.Equal(t, int64(10), server.tracker.Inbounds()["Edge"].Upload)
		code, body, _ = call(t, server, admin, http.MethodPut, "/api/inbounds/SOCKS5%201", current)
		require.Equal(t, http.StatusBadRequest, code)
		require.Equal(t, "inbound 'SOCKS5 1' does not exist", body["error"])
		code, _, _ = call(t, server, admin, http.MethodPut, "/api/inbounds/Edge", "text")
		require.Equal(t, http.StatusBadRequest, code)
		code, _, _ = call(t, server, admin, http.MethodPost, "/api/inbounds/Edge/move",
			moveRequest{Delta: 1})
		require.Equal(t, http.StatusOK, code)
		require.Equal(t, "Edge", server.store.Snapshot().Inbounds[1].ID)
		code, _, _ = call(t, server, admin, http.MethodPost, "/api/inbounds/Edge/move", "text")
		require.Equal(t, http.StatusBadRequest, code)
		code, body, _ = call(t, server, admin, http.MethodPost, "/api/inbounds/Edge/restart", nil)
		require.Equal(t, http.StatusBadRequest, code)
		require.Equal(t, "inbound 'Edge' does not exist", body["error"])
		code, body, _ = call(t, server, admin, http.MethodGet, "/api/inbounds/Edge/log", nil)
		require.Equal(t, http.StatusOK, code)
		require.Equal(t, []any{}, body["lines"])
	}
	{
		server.synchronize()
		states := server.manager.Inbounds()
		require.Contains(t, states, "Edge")
		require.Contains(t, states, "OpenVPN 1")
		code, body, _ := call(t, server, admin, http.MethodGet, "/api/inbounds", nil)
		require.Equal(t, http.StatusOK, code)
		status := body["inbounds"].([]any)[1].(map[string]any)["status"].(map[string]any)
		require.NotEqual(t, "disabled", status["state"])
		code, _, _ = call(t, server, admin, http.MethodPost, "/api/inbounds/Edge/restart", nil)
		require.Equal(t, http.StatusOK, code)
		code, _, _ = call(t, server, viewer, http.MethodPost, "/api/inbounds/Edge/stop", nil)
		require.Equal(t, http.StatusForbidden, code)
		code, _, _ = call(t, server, admin, http.MethodPost, "/api/inbounds/Edge/stop", nil)
		require.Equal(t, http.StatusOK, code)
		require.Equal(t, link.StateStopped, server.manager.Inbounds()["Edge"].State)
		require.NotContains(t, server.manager.Serving(), "Edge")
		code, _, _ = call(t, server, admin, http.MethodPost, "/api/inbounds/Edge/start", nil)
		require.Equal(t, http.StatusOK, code)
		require.Contains(t, server.manager.Serving(), "Edge")
		code, body, _ = call(t, server, admin, http.MethodPost, "/api/inbounds/missing/start", nil)
		require.Equal(t, http.StatusBadRequest, code)
		require.Equal(t, "inbound 'missing' does not exist", body["error"])
		code, _, _ = call(t, server, admin, http.MethodDelete, "/api/inbounds/Edge", nil)
		require.Equal(t, http.StatusOK, code)
		code, body, _ = call(t, server, admin, http.MethodDelete, "/api/inbounds/Edge", nil)
		require.Equal(t, http.StatusBadRequest, code)
		require.Equal(t, "inbound 'Edge' does not exist", body["error"])
		server.synchronize()
		require.NotContains(t, server.manager.Inbounds(), "Edge")
	}
}

func TestServer_LoginLimit(t *testing.T) {
	server := makeServer(t)
	for range loginFreeFailures {
		code, body, _ := call(t, server, nil, http.MethodPost, "/api/login",
			loginRequest{Username: "admin", Password: "wrong"})
		require.Equal(t, http.StatusUnauthorized, code)
		require.Equal(t, "invalid user name or password", body["error"])
	}
	code, body, cookie := call(t, server, nil, http.MethodPost, "/api/login",
		loginRequest{Username: "admin", Password: "secret123"})
	require.Equal(t, http.StatusTooManyRequests, code)
	require.Equal(t, "too many failed logins, try again in 1m0s", body["error"])
	require.Nil(t, cookie)
	server.guard.now = func() time.Time {
		return time.Now().Add(loginLockout)
	}
	login(t, server, "admin", "secret123")
	require.Empty(t, server.guard.failures)
}

func TestServer_Outbounds(t *testing.T) {
	server := makeServer(t)
	admin := login(t, server, "admin", "secret123")
	// NOTE: The HOST outbound is up when its probe target accepts a TCP connection: a local
	// listener instead of 1.1.1.1:443, which a machine without Internet cannot reach.
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = listener.Close()
	})
	go func() {
		for {
			connection, err := listener.Accept()
			if err != nil {
				return
			}
			_ = connection.Close()
		}
	}()
	require.NoError(t, server.store.Update(func(config *config.Config) error {
		config.Settings.ProbeTarget = listener.Addr().String()
		return nil
	}))
	for _, outbound := range []config.Outbound{
		{Type: config.TypeHost, Enabled: true, Autostart: true, Statistics: true},
		{Type: config.TypeSocks5, Enabled: true, Autostart: true, Socks5: &config.Socks5Options{
			Server: "127.0.0.1", Port: 1, Username: "user", Password: "pass"}},
		{Type: config.TypeHTTP, HTTP: &config.HTTPOptions{Server: "proxy.test",
			Port: 3128, Password: "pass", Single: true}},
		{Type: config.TypeOpenVPN, OpenVPN: &config.OpenVPNOptions{Config: sampleOpenVPN,
			Password: "pass", OTPKey: "GEZDGNBVGY3TQOJQ", KeyPassword: "key"}},
		{Type: config.TypeAmneziaWG, AmneziaWG: &config.AmneziaWGOptions{Config: sampleTunnel}}} {
		code, body, _ := call(t, server, admin, http.MethodPost, "/api/outbounds", outbound)
		require.Equal(t, http.StatusOK, code, body)
	}
	code, body, _ := call(t, server, admin, http.MethodPost, "/api/outbounds",
		config.Outbound{Type: "unknown"})
	require.Equal(t, http.StatusBadRequest, code)
	require.Equal(t, "unexpected outbound type 'unknown'", body["error"])
	code, _, _ = call(t, server, admin, http.MethodPost, "/api/outbounds", "text")
	require.Equal(t, http.StatusBadRequest, code)
	server.synchronize()
	require.Eventually(t, func() bool {
		state := server.manager.Status()["SOCKS5 1"].State
		return state == link.StateReconnecting || state == link.StateFailed
	}, 10*time.Second, 20*time.Millisecond)
	{
		code, body, _ := call(t, server, admin, http.MethodGet, "/api/outbounds", nil)
		require.Equal(t, http.StatusOK, code)
		require.NotContains(t, body, "groups")
		views := body["outbounds"].([]any)
		require.Len(t, views, 5)
		first, second := views[0].(map[string]any), views[1].(map[string]any)
		require.Equal(t, "HOST 1", first["id"])
		require.Equal(t, "unused", first["usage"])
		require.Equal(t, false, first["redacted"])
		require.Equal(t, "pass", second["socks5"].(map[string]any)["password"])
		require.Equal(t, "reconnecting", second["status"].(map[string]any)["state"])
		require.Equal(t, "disabled", views[2].(map[string]any)["usage"])
		require.Equal(t, "disabled", views[3].(map[string]any)["status"].(map[string]any)["state"])
	}
	{
		code, _, _ := call(t, server, admin, http.MethodPost, "/api/users",
			userRequest{Name: "viewer", Role: config.RoleUser, Password: "viewer123", Confirm: "viewer123"})
		require.Equal(t, http.StatusOK, code)
		viewer := login(t, server, "viewer", "viewer123")
		code, body, _ := call(t, server, viewer, http.MethodGet, "/api/outbounds", nil)
		require.Equal(t, http.StatusOK, code)
		views := body["outbounds"].([]any)
		require.Equal(t, true, views[1].(map[string]any)["redacted"])
		require.Equal(t, "", views[1].(map[string]any)["socks5"].(map[string]any)["password"])
		require.Equal(t, "user", views[1].(map[string]any)["socks5"].(map[string]any)["username"])
		require.Equal(t, "", views[2].(map[string]any)["http"].(map[string]any)["password"])
		tunnel := views[3].(map[string]any)["openvpn"].(map[string]any)
		require.Equal(t, "", tunnel["config"])
		require.Equal(t, "", tunnel["otp_key"])
		require.Equal(t, "", views[4].(map[string]any)["amneziawg"].(map[string]any)["config"])
		code, _, _ = call(t, server, viewer, http.MethodGet, "/api/outbounds/HOST%201/log", nil)
		require.Equal(t, http.StatusForbidden, code)
	}
	{
		code, body, _ := call(t, server, nil, http.MethodGet, "/api/history", nil)
		require.Equal(t, http.StatusOK, code)
		require.Equal(t, 5.0, body["step"])
		require.Equal(t, []any{}, body["samples"])
		code, body, _ = call(t, server, nil, http.MethodGet, "/api/history?since=bad", nil)
		require.Equal(t, http.StatusBadRequest, code)
		require.Equal(t, `cannot parse "bad" as time`, body["error"])
		code, body, _ = call(t, server, nil, http.MethodGet, "/api/dashboard", nil)
		require.Equal(t, http.StatusOK, code)
		views := body["outbounds"].([]any)
		second := views[1].(map[string]any)
		require.Equal(t, "SOCKS5 1", second["id"])
		require.NotContains(t, second, "socks5")
		require.Equal(t, "reconnecting", second["status"].(map[string]any)["state"])
		require.Equal(t, "", second["status"].(map[string]any)["message"])
		require.Empty(t, body["warnings"])
		require.Equal(t, map[string]any{"outbounds": 5.0, "outbounds_enabled": 2.0,
			"outbounds_up": 1.0, "fallbacks": 0.0, "routes": 0.0, "rules": 0.0}, body["counts"])
		require.Contains(t, body["failure"], "failed to check router configuration")
		require.Equal(t, 7899.0, body["proxy_port"])
	}
	{
		code, _, _ := call(t, server, admin, http.MethodPut, "/api/outbounds/SOCKS5%201",
			config.Outbound{Enabled: true, Socks5: &config.Socks5Options{
				Server: "127.0.0.1", Port: 2}})
		require.Equal(t, http.StatusOK, code)
		code, _, _ = call(t, server, admin, http.MethodPut, "/api/outbounds/SOCKS5%201", 5)
		require.Equal(t, http.StatusBadRequest, code)
		code, body, _ := call(t, server, admin, http.MethodPut, "/api/outbounds/missing",
			config.Outbound{})
		require.Equal(t, "outbound 'missing' does not exist", body["error"])
		require.Equal(t, http.StatusBadRequest, code)
		code, _, _ = call(t, server, admin, http.MethodPost, "/api/outbounds/SOCKS5%201/move",
			moveRequest{Delta: -1})
		require.Equal(t, http.StatusOK, code)
		code, _, _ = call(t, server, admin, http.MethodPost, "/api/outbounds/SOCKS5%201/move", "x")
		require.Equal(t, http.StatusBadRequest, code)
		snapshot := server.store.Snapshot()
		require.Equal(t, "SOCKS5 1", snapshot.Outbounds[0].ID)
		require.False(t, snapshot.Outbounds[0].Autostart)
		require.Equal(t, 2, snapshot.Outbounds[0].Socks5.Port)
	}
	{
		code, _, _ := call(t, server, admin, http.MethodPost, "/api/outbounds/HOST%201/restart", nil)
		require.Equal(t, http.StatusOK, code)
		code, body, _ := call(t, server, admin, http.MethodPost, "/api/outbounds/HTTP%201/restart",
			nil)
		require.Equal(t, http.StatusBadRequest, code)
		require.Equal(t, "outbound 'HTTP 1' is disabled", body["error"])
		code, body, _ = call(t, server, admin, http.MethodPost, "/api/outbounds/HOST%201/stop",
			nil)
		require.Equal(t, http.StatusOK, code, body)
		require.Equal(t, link.StateStopped, server.manager.Status()["HOST 1"].State)
		code, body, _ = call(t, server, admin, http.MethodPost,
			"/api/outbounds/HOST%201/start", nil)
		require.Equal(t, http.StatusOK, code, body)
		require.NotEqual(t, link.StateStopped, server.manager.Status()["HOST 1"].State)
		code, body, _ = call(t, server, admin, http.MethodPost, "/api/outbounds",
			map[string]any{"type": config.TypeHost})
		require.Equal(t, http.StatusOK, code)
		require.Equal(t, true, body["autostart"])
		code, body, _ = call(t, server, admin, http.MethodPost, "/api/inbounds",
			map[string]any{"type": config.TypeSocks5, "anonymous": true})
		require.Equal(t, http.StatusOK, code)
		require.Equal(t, true, body["autostart"])
		code, _, _ = call(t, server, admin, http.MethodDelete, "/api/inbounds/SOCKS5%201", nil)
		require.Equal(t, http.StatusOK, code)
		code, _, _ = call(t, server, admin, http.MethodDelete, "/api/outbounds/HOST%202", nil)
		require.Equal(t, http.StatusOK, code)
		code, body, _ = call(t, server, admin, http.MethodGet, "/api/outbounds/HOST%201/log", nil)
		require.Equal(t, http.StatusOK, code)
		require.Contains(t, body, "lines")
		code, body, _ = call(t, server, admin, http.MethodGet, "/api/interfaces", nil)
		require.Equal(t, http.StatusOK, code)
		require.Contains(t, body, "list")
		code, body, _ = call(t, server, admin, http.MethodGet, "/api/targets", nil)
		require.Equal(t, http.StatusOK, code)
		require.Len(t, body["list"], 7)
		require.Equal(t, map[string]any{"id": "DIRECT", "kind": "builtin", "enabled": true,
			"state": "up"}, body["list"].([]any)[0])
		require.Equal(t, "disabled", body["list"].([]any)[4].(map[string]any)["state"])
		for _, fallback := range []config.Fallback{{ID: "Alive", Enabled: true,
			Outbounds: []string{"HTTP 1", "HOST 1"}}, {ID: "Dead", Enabled: true,
			Outbounds: []string{"HTTP 1"}}, {ID: "Off", Outbounds: []string{"HOST 1"}},
			{ID: "Spare", Enabled: true, Outbounds: []string{"HTTP 1", "DIRECT"}},
			{ID: "Block", Enabled: true, Outbounds: []string{"REJECT"}},
			{ID: "Checked", Enabled: true, HealthCheck: true, Outbounds: []string{"REJECT"}}} {
			code, _, _ = call(t, server, admin, http.MethodPost, "/api/fallbacks", fallback)
			require.Equal(t, http.StatusOK, code)
		}
		states := func() map[string]any {
			_, body, _ := call(t, server, admin, http.MethodGet, "/api/targets", nil)
			result := map[string]any{}
			for _, item := range body["list"].([]any) {
				result[item.(map[string]any)["id"].(string)] = item.(map[string]any)["state"]
			}
			return result
		}
		require.Eventually(t, func() bool {
			return states()["Alive"] == "up"
		}, 10*time.Second, 50*time.Millisecond)
		require.Equal(t, "down", states()["Dead"])
		require.Equal(t, "disabled", states()["Off"])
		require.Equal(t, "up", states()["Spare"])
		require.Equal(t, "up", states()["Block"])
		require.Equal(t, "down", states()["Checked"])
		for _, id := range []string{"Alive", "Dead", "Off", "Spare", "Block", "Checked"} {
			code, _, _ = call(t, server, admin, http.MethodDelete, "/api/fallbacks/"+id, nil)
			require.Equal(t, http.StatusOK, code)
		}
		code, body, _ = call(t, server, admin, http.MethodPost, "/api/import/amneziawg",
			importRequest{Text: sampleTunnel})
		require.Equal(t, http.StatusOK, code)
		require.Equal(t, strings.TrimSpace(sampleTunnel)+"\n", body["config"])
		code, _, _ = call(t, server, admin, http.MethodPost, "/api/import/amneziawg",
			importRequest{Text: "vpn://broken"})
		require.Equal(t, http.StatusBadRequest, code)
		code, _, _ = call(t, server, admin, http.MethodPost, "/api/import/amneziawg", 5)
		require.Equal(t, http.StatusBadRequest, code)
		code, _, _ = call(t, server, admin, http.MethodDelete, "/api/outbounds/HTTP%201", nil)
		require.Equal(t, http.StatusOK, code)
		require.Len(t, server.store.Snapshot().Outbounds, 4)
	}
}

func TestServer_Persistence(t *testing.T) {
	server := makeServer(t)
	admin := login(t, server, "admin", "secret123")
	recovery := &config.Recovery{Enabled: false, Delay: 77, Attempts: 5}
	monitoring := &config.Monitoring{Enabled: false, Interval: 44, Timeout: 7, Retries: 6,
		Target: "9.9.9.9:53"}
	dns := config.DNSOptions{Servers: []string{"10.1.1.1", "tls://1.1.1.1"}, Exit: config.ViaHost}
	for _, outbound := range []config.Outbound{
		{ID: "H", Type: config.TypeHost, Host: &config.HostOptions{Mode: config.HostInterface,
			Interface: "lo", Gateway: "127.0.0.2"}},
		{ID: "S", Type: config.TypeSocks5, Socks5: &config.Socks5Options{Server: "s.test",
			Port: 1081, Username: "u", Password: "p", TLS: true, SkipCertVerify: true}},
		{ID: "P", Type: config.TypeHTTP, HTTP: &config.HTTPOptions{Server: "h.test", Port: 3129,
			HTTPSServer: "hs.test", HTTPSPort: 3130, FTPServer: "f.test", FTPPort: 3131,
			Username: "u", Password: "p", TLS: true, SkipCertVerify: true}},
		{ID: "V", Type: config.TypeOpenVPN, Monitoring: monitoring,
			OpenVPN: &config.OpenVPNOptions{Config: sampleOpenVPN, Username: "u", Password: "p",
				OTPKey: "JBSWY3DPEHPK3PXP", OTPMode: config.OTPAppend, KeyPassword: "k",
				UseRoutes: true}},
		{ID: "A", Type: config.TypeAmneziaWG, Monitoring: monitoring,
			AmneziaWG: &config.AmneziaWGOptions{Config: sampleTunnel, UseRoutes: true}}} {
		outbound.Attempts, outbound.ReconnectTimeout, outbound.Verbose = 9, 33, true
		outbound.Recovery, outbound.DNS = recovery, dns
		send(t, server, admin, http.MethodPost, "/api/outbounds", outbound)
	}
	send(t, server, admin, http.MethodPost, "/api/outbounds", map[string]any{"id": "D",
		"type": "openvpn", "openvpn": map[string]any{"config": sampleOpenVPN}})
	send(t, server, admin, http.MethodPost, "/api/outbounds", map[string]any{"id": "W",
		"type": "amneziawg", "amneziawg": map[string]any{"config": sampleTunnel}})
	snapshot := server.store.Snapshot()
	require.False(t, snapshot.Outbounds[3].OpenVPN.UseDNS)
	require.False(t, snapshot.Outbounds[4].AmneziaWG.UseDNS)
	require.True(t, snapshot.Outbounds[5].OpenVPN.UseDNS)
	require.True(t, snapshot.Outbounds[6].AmneziaWG.UseDNS)
	send(t, server, admin, http.MethodPost, "/api/fallbacks", config.Fallback{ID: "F",
		Outbounds: []string{"S", "P"}, URL: "https://x.test/", Interval: 77})
	send(t, server, admin, http.MethodPost, "/api/routes", config.Route{ID: "R1",
		Directive: "DOMAIN-SUFFIX", Target: "F", Params: []string{"a.test"}})
	send(t, server, admin, http.MethodPost, "/api/inbounds", config.Inbound{ID: "I1",
		Type: config.TypeSocks5, Attempts: 8, ReconnectTimeout: 22, Recovery: recovery,
		Verbose: true, Port: 7810, Outbound: "S", Anonymous: true,
		Users:  []config.InboundUser{{Name: "al", Password: "pw"}},
		Socks5: &config.Socks5Server{Listen: "127.0.0.1", TLS: true}})
	send(t, server, admin, http.MethodPost, "/api/inbounds", map[string]any{"id": "I2",
		"type": "openvpn", "attempts": 7, "reconnect_timeout": 21, "verbose": true, "port": 7811,
		"outbound": config.ViaHost, "users": []any{map[string]any{"enabled": true, "name": "bob",
			"password": "builder"}}, "openvpn": map[string]any{"server": "vpn.my.test",
			"public_port": 11194, "listen": "0.0.0.0", "protocol": "tcp", "network": "10.99.0.0/24",
			"redirect_gateway": false, "routes": []string{"192.168.5.0/24"},
			"dns": []string{"10.99.0.1"}, "client_to_client": true, "max_clients": 9,
			"keepalive_interval": 11, "keepalive_timeout": 66, "renegotiation": 1234, "mtu": 1400,
			"ciphers": "AES-128-GCM", "digest": "SHA512", "tls_version": "1.3", "verbosity": 5,
			"otp": true}})
	settings := send(t, server, admin, http.MethodGet, "/api/settings", nil)
	for name, value := range map[string]any{"mixed_port": 7999, "bind_address": "127.0.0.1",
		"default_target": "V", "log_level": "debug", "ipv6": true, "anonymous_dashboard": false,
		"connectivity_checks": false, "probe_target": "8.8.8.8:53", "check_interval": 61,
		"capture": false, "ping_filter": false, "unreachable_limit": 55,
		"unreachable_lifetime": 3601, "autostart": false, "log_lines": 444,
		"verbose_log_lines": 4444, "clear_log_on_restart": false, "time_manual": true,
		"time_servers": []string{"ntp.test"}, "time_tolerance": 3, "time_interval": 7200,
		"time_wait": 30, "time_check_off": true,
		"dns": map[string]any{"servers": []string{"9.9.9.9"}, "exit": "S"}} {
		settings[name] = value
	}
	send(t, server, admin, http.MethodPut, "/api/settings", settings)
	original := server.store.Snapshot()
	original.Secret, original.Users = "", nil
	for _, kind := range []string{"outbounds", "inbounds", "fallbacks", "routes"} {
		body := send(t, server, admin, http.MethodGet, "/api/"+kind, nil)
		views, key := body[kind], "id"
		if kind == "fallbacks" {
			views = body["list"]
		} else if kind == "routes" {
			key = "key"
		}
		for _, item := range views.([]any) {
			view := item.(map[string]any)
			for _, name := range []string{"status", "traffic", "usage", "redacted"} {
				delete(view, name)
			}
			send(t, server, admin, http.MethodPut, "/api/"+kind+"/"+url.PathEscape(view[key].(string)),
				view)
		}
	}
	snapshot = server.store.Snapshot()
	snapshot.Secret, snapshot.Users = "", nil
	require.Equal(t, original, snapshot)
	{
		backup := send(t, server, admin, http.MethodGet, "/api/backup", nil)
		other := makeServer(t)
		send(t, other, login(t, other, "admin", "secret123"), http.MethodPost, "/api/backup", backup)
		snapshot := other.store.Snapshot()
		snapshot.Secret, snapshot.Users = "", nil
		require.Equal(t, original, snapshot)
	}
	{
		store, err := config.Open(filepath.Dir(server.statePath))
		require.NoError(t, err)
		snapshot := store.Snapshot()
		snapshot.Secret, snapshot.Users = "", nil
		require.Equal(t, original, snapshot)
	}
}

func TestServer_Problems(t *testing.T) {
	server := makeServer(t)
	path := filepath.Join(server.options.ConfigPath, "proximity.json")
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	fields := map[string]any{}
	require.NoError(t, json.Unmarshal(data, &fields))
	fields["outbounds"] = []any{map[string]any{"id": "Broken", "type": "socks5", "slot": 1}}
	data, err = json.Marshal(fields)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, data, 0o600))
	server.manager.Close()
	messages := []string{}
	options := server.options
	options.Logf = func(format string, arguments ...any) {
		messages = append(messages, fmt.Sprintf(format, arguments...))
	}
	server, err = New(options)
	require.NoError(t, err)
	t.Cleanup(server.manager.Close)
	require.Regexp(t, `configuration has 1 problems, the damaged file is kept as `+
		`'proximity\.invalid-\d+\.json'`, strings.Join(messages, "\n"))
	require.Contains(t, messages, "configuration problem: outbound 'Broken': failed to check "+
		"outbound 'Broken': invalid server address ''")
	admin := login(t, server, "admin", "secret123")
	code, _, _ := call(t, server, nil, http.MethodGet, "/api/problems", nil)
	require.Equal(t, http.StatusUnauthorized, code)
	code, body, _ := call(t, server, admin, http.MethodGet, "/api/problems", nil)
	require.Equal(t, http.StatusOK, code)
	require.Equal(t, []any{map[string]any{"kind": "outbound", "id": "Broken", "kept": false,
		"reason": "failed to check outbound 'Broken': invalid server address ''"}},
		body["items"])
	require.FileExists(t, filepath.Join(server.options.ConfigPath, body["backup"].(string)))
	{
		code, _, _ = call(t, server, admin, http.MethodPost, "/api/users", userRequest{
			Name: "olivia", Role: config.RoleOperator, Password: "operator1", Confirm: "operator1"})
		require.Equal(t, http.StatusOK, code)
		operator := login(t, server, "olivia", "operator1")
		code, _, _ = call(t, server, operator, http.MethodDelete, "/api/problems", nil)
		require.Equal(t, http.StatusForbidden, code)
		report := filepath.Join(server.options.ConfigPath, "proximity.problems.json")
		require.NoError(t, os.Remove(report))
		require.NoError(t, os.MkdirAll(filepath.Join(report, "folder"), 0o700))
		code, body, _ = call(t, server, admin, http.MethodDelete, "/api/problems", nil)
		require.Equal(t, http.StatusBadRequest, code)
		require.Contains(t, body["error"], "failed to remove file")
		require.NoError(t, os.RemoveAll(report))
	}
	code, _, _ = call(t, server, admin, http.MethodDelete, "/api/problems", nil)
	require.Equal(t, http.StatusOK, code)
	code, body, _ = call(t, server, admin, http.MethodGet, "/api/problems", nil)
	require.Equal(t, http.StatusOK, code)
	require.Empty(t, body["items"])
}

func TestServer_ProvidedRoutes(t *testing.T) {
	server := makeServer(t)
	admin := login(t, server, "admin", "secret123")
	code, _, _ := call(t, server, admin, http.MethodPost, "/api/outbounds", config.Outbound{
		Type: config.TypeAmneziaWG, Enabled: true, AmneziaWG: &config.AmneziaWGOptions{
			Config: sampleTunnel + "AllowedIPs = 10.55.0.0/16\n", UseRoutes: true}})
	require.Equal(t, http.StatusOK, code)
	code, _, _ = call(t, server, admin, http.MethodPost, "/api/routes", config.Route{
		Directive: "DOMAIN", Target: "DIRECT", Enabled: true, Params: []string{"a.test"}})
	require.Equal(t, http.StatusOK, code)
	require.NoError(t, server.store.Update(func(config *config.Config) error {
		_, err := config.SetRoutes("AmneziaWG 1", true, true, []string{"10.55.0.0/16"})
		return err
	}))
	snapshot := server.store.Snapshot()
	require.Len(t, snapshot.Routes, 2)
	require.Equal(t, "AmneziaWG 1", snapshot.Routes[0].Provided)
	require.True(t, snapshot.Routes[0].Enabled)
	key := url.PathEscape(snapshot.Routes[0].Key)
	{
		code, _, _ := call(t, server, admin, http.MethodPut, "/api/routes/"+key,
			config.Route{Enabled: false, Directive: "DOMAIN", Params: []string{"ignored.test"}})
		require.Equal(t, http.StatusOK, code)
		route := server.store.Snapshot().Routes[0]
		require.Equal(t, []string{"10.55.0.0/16"}, route.Params)
		require.True(t, route.Off)
		require.False(t, route.Enabled)
		code, _, _ = call(t, server, admin, http.MethodPut, "/api/routes/"+key,
			config.Route{Enabled: true})
		require.Equal(t, http.StatusOK, code)
		require.False(t, server.store.Snapshot().Routes[0].Off)
		code, body, _ := call(t, server, admin, http.MethodDelete, "/api/routes/"+key, nil)
		require.Equal(t, http.StatusBadRequest, code)
		require.Equal(t, "provided route is read-only", body["error"])
		code, _, _ = call(t, server, admin, http.MethodPost, "/api/routes/"+key+"/move",
			map[string]int{"delta": 1})
		require.Equal(t, http.StatusOK, code)
		require.Equal(t, "AmneziaWG 1", server.store.Snapshot().Routes[1].Provided)
	}
	{
		server.synchronize()
		snapshot := server.store.Snapshot()
		require.Len(t, snapshot.Routes, 2)
		require.False(t, snapshot.Routes[1].Enabled)
		require.Equal(t, []string{"10.55.0.0/16"}, snapshot.Routes[1].Params)
		outbound := snapshot.Outbounds[0]
		outbound.AmneziaWG.UseRoutes = false
		code, _, _ := call(t, server, admin, http.MethodPut, "/api/outbounds/AmneziaWG%201",
			outbound)
		require.Equal(t, http.StatusOK, code)
		server.synchronize()
		require.Len(t, server.store.Snapshot().Routes, 1)
	}
	{
		code, _, cookie := call(t, server, nil, http.MethodGet, "/api/session", nil)
		require.Equal(t, http.StatusOK, code)
		require.Nil(t, cookie)
		first := fetch(server, "/api/session").Header().Get(instanceHeader)
		require.NotEmpty(t, first)
		require.Equal(t, first, fetch(server, "/api/dashboard").Header().Get(instanceHeader))
		time.Sleep(time.Millisecond)
		other := makeServer(t)
		require.NotEqual(t, first, fetch(other, "/api/session").Header().Get(instanceHeader))
	}
}

func TestServer_Rename(t *testing.T) {
	server := makeServer(t)
	admin := login(t, server, "admin", "secret123")
	for _, outbound := range []config.Outbound{
		{Type: config.TypeHost, Enabled: true, Statistics: true},
		{Type: config.TypeHost, Enabled: true, Statistics: true}} {
		code, _, _ := call(t, server, admin, http.MethodPost, "/api/outbounds", outbound)
		require.Equal(t, http.StatusOK, code)
	}
	code, _, _ := call(t, server, admin, http.MethodPost, "/api/fallbacks",
		config.Fallback{Enabled: true, Outbounds: []string{"HOST 1", "HOST 2"}})
	require.Equal(t, http.StatusOK, code)
	code, body, _ := call(t, server, admin, http.MethodPost, "/api/routes", config.Route{
		Directive: "DOMAIN", Target: "HOST 1", Enabled: true, Params: []string{"a.test"}})
	require.Equal(t, http.StatusOK, code)
	require.Equal(t, "Route 1", body["id"])
	key := body["key"].(string)
	server.synchronize()
	server.tracker.Update(router.Connections{Items: []router.Connection{{ID: "1", Upload: 10,
		Download: 20, Chains: []string{"HOST 1"}}}, Upload: 10, Download: 20}, nil)
	{
		code, _, _ := call(t, server, admin, http.MethodPut, "/api/outbounds/HOST%201",
			config.Outbound{ID: " Uplink ", Enabled: true, Statistics: true})
		require.Equal(t, http.StatusOK, code)
		snapshot := server.store.Snapshot()
		require.Equal(t, "Uplink", snapshot.Outbounds[0].ID)
		require.Equal(t, []string{"Uplink", "HOST 2"}, snapshot.Fallbacks[0].Outbounds)
		require.Equal(t, "Uplink", snapshot.Routes[0].Target)
		traffic, _ := server.tracker.Snapshot()
		require.Equal(t, int64(10), traffic["Uplink"].Upload)
		require.NotContains(t, traffic, "HOST 1")
		code, body, _ := call(t, server, admin, http.MethodPut, "/api/outbounds/Uplink",
			config.Outbound{ID: "HOST 2", Enabled: true})
		require.Equal(t, http.StatusBadRequest, code)
		require.Equal(t, "ID 'HOST 2' already exists", body["error"])
		code, body, _ = call(t, server, admin, http.MethodPut, "/api/outbounds/Uplink",
			config.Outbound{ID: "Fallback 1", Enabled: true})
		require.Equal(t, "ID 'Fallback 1' already exists", body["error"])
		require.Equal(t, http.StatusBadRequest, code)
	}
	{
		code, _, _ := call(t, server, admin, http.MethodPut, "/api/fallbacks/Fallback%201",
			config.Fallback{ID: "Chain", Enabled: true, Outbounds: []string{"Uplink"}})
		require.Equal(t, http.StatusOK, code)
		code, body, _ := call(t, server, admin, http.MethodPut, "/api/fallbacks/Chain",
			config.Fallback{ID: "Uplink", Enabled: true, Outbounds: []string{"Uplink"}})
		require.Equal(t, http.StatusBadRequest, code)
		require.Equal(t, "ID 'Uplink' already exists", body["error"])
		code, _, _ = call(t, server, admin, http.MethodPut, "/api/routes/"+key, config.Route{
			ID: "Work", Directive: "DOMAIN", Target: "Chain", Enabled: true,
			Params: []string{"a.test"}})
		require.Equal(t, http.StatusOK, code)
		code, body, _ = call(t, server, admin, http.MethodPost, "/api/routes", config.Route{
			ID: "Work", Directive: "DOMAIN", Target: "Chain", Params: []string{"b.test"}})
		require.Equal(t, http.StatusBadRequest, code)
		require.Equal(t, "route ID 'Work' already exists", body["error"])
		snapshot := server.store.Snapshot()
		require.Equal(t, "Chain", snapshot.Fallbacks[0].ID)
		require.Equal(t, "Work", snapshot.Routes[0].ID)
		require.Equal(t, "Chain", snapshot.Routes[0].Target)
	}
}

func TestServer_Report(t *testing.T) {
	server := makeServer(t)
	admin := login(t, server, "admin", "secret123")
	code, body, _ := call(t, server, admin, http.MethodPost, "/api/users",
		userRequest{Name: "viewer", Password: "viewer123", Confirm: "viewer123",
			Role: config.RoleUser})
	require.Equal(t, http.StatusOK, code, body)
	viewer := login(t, server, "viewer", "viewer123")
	code, body, _ = call(t, server, admin, http.MethodPost, "/api/outbounds",
		config.Outbound{Type: config.TypeSocks5, Enabled: true, Socks5: &config.Socks5Options{
			Server: "192.0.2.1", Port: 1080, Username: "alice", Password: "hidden-password"}})
	require.Equal(t, http.StatusOK, code, body)
	code, body, _ = call(t, server, admin, http.MethodPost, "/api/inbounds",
		map[string]any{"type": config.TypeSocks5, "enabled": true, "users": []map[string]any{
			{"enabled": true, "name": "bob", "password": "inbound-password"}}})
	require.Equal(t, http.StatusOK, code, body)
	server.synchronize()
	server.mutex.Lock()
	server.system, server.source = []string{"127.0.0.1"}, "/test/resolv.conf"
	server.mutex.Unlock()
	code, _, _ = call(t, server, viewer, http.MethodGet, "/api/report", nil)
	require.Equal(t, http.StatusForbidden, code)
	request := httptest.NewRequest(http.MethodGet, "/api/report", nil)
	request.AddCookie(admin)
	recorder := httptest.NewRecorder()
	server.mux.ServeHTTP(recorder, request)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Equal(t, "application/zip", recorder.Header().Get("Content-Type"))
	require.Regexp(t, `^attachment; filename="proximity-report-\d{8}-\d{6}\.zip"$`,
		recorder.Header().Get("Content-Disposition"))
	archive, err := zip.NewReader(bytes.NewReader(recorder.Body.Bytes()),
		int64(recorder.Body.Len()))
	require.NoError(t, err)
	files := map[string]string{}
	for _, file := range archive.File {
		reader, err := file.Open()
		require.NoError(t, err)
		data, err := io.ReadAll(reader)
		require.NoError(t, err)
		require.NoError(t, reader.Close())
		files[file.Name] = string(data)
	}
	require.Equal(t, []string{"checks.txt", "config.json", "host-files.txt",
		"logs/inbound-SOCKS5-1.log", "logs/outbound-SOCKS5-1.log", "logs/system.log",
		"network.txt", "router.json", "status.json", "storage.txt", "summary.txt"},
		slices.Sorted(maps.Keys(files)))
	snapshot := server.store.Snapshot()
	for name, data := range files {
		for _, secret := range []string{"hidden-password", "inbound-password", "alice",
			snapshot.Secret, snapshot.Users[0].PasswordHash} {
			require.NotContains(t, data, secret, name)
		}
	}
	require.Contains(t, files["config.json"], `"password": "<redacted>"`)
	require.Contains(t, files["config.json"], `"name": "bob"`)
	require.True(t, json.Valid([]byte(files["status.json"])))
	require.Contains(t, files["summary.txt"], "Proximity report, created ")
	require.Contains(t, files["summary.txt"],
		"DNS servers of the host: 127.0.0.1 (from /test/resolv.conf)")
	require.Contains(t, files["summary.txt"], "Outbounds (1):\n  - 'SOCKS5 1' socks5, enabled true")
	require.Contains(t, files["summary.txt"], "Inbounds (1):\n  - 'SOCKS5 1' socks5 port ")
	require.True(t, strings.HasPrefix(files["checks.txt"],
		"DNS server of the host 127.0.0.1:53 from the container: "), files["checks.txt"])
	require.Contains(t, files["checks.txt"],
		"\nResolver of the router, example.com: the router does not run\n")
	require.Contains(t, files["checks.txt"], "\nResolver of the container, example.com: ")
	require.Contains(t, files["network.txt"], "$ "+server.options.Tools.IP+" address show\n")
	require.Contains(t, files["network.txt"], "failed to run '"+server.options.Tools.IP+"'")
	require.Contains(t, files["host-files.txt"], "==> /etc/hosts <==\n")
	require.Contains(t, files["storage.txt"], "proximity.json")
	require.Contains(t, files["logs/system.log"], "created administrator 'admin'")
	require.Contains(t, strings.Join(server.journal.snapshot(), "\n"),
		"report created by 'admin'")
	{
		server.mutex.Lock()
		server.system, server.source = []string{}, ""
		server.mutex.Unlock()
		server.options.Tools.ResolvConf = []string{"/test/missing.conf"}
		server.options.Tools.Iptables, server.options.RunPath = "/bin/true", ""
		summary := string(server.reportSummary(server.store.Snapshot(), time.Now()))
		require.Contains(t, summary,
			"DNS servers of the host: none (no usable server in /test/missing.conf)")
		network := string(server.reportNetwork(context.Background()))
		require.Contains(t, network, "$ /bin/true -w -t nat -S\n\n")
		require.Contains(t, string(server.reportHostFiles()),
			"==> /test/missing.conf <==\nfailed to read file: ")
		require.NotEmpty(t, server.reportStorage())
		require.Empty(t, joinLines(nil))
	}
}

func TestServer_RouterControl(t *testing.T) {
	server := makeServer(t)
	admin := login(t, server, "admin", "secret123")
	code, _, _ := call(t, server, admin, http.MethodPost, "/api/users",
		userRequest{Name: "viewer", Role: config.RoleUser, Password: "viewer123",
			Confirm: "viewer123"})
	require.Equal(t, http.StatusOK, code)
	viewer := login(t, server, "viewer", "viewer123")
	code, _, _ = call(t, server, admin, http.MethodPost, "/api/inbounds", config.Inbound{
		Type: config.TypeSocks5, Enabled: true, Autostart: true, Anonymous: true})
	require.Equal(t, http.StatusOK, code)
	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan struct{})
	go func() {
		server.loop(ctx)
		close(finished)
	}()
	defer func() {
		cancel()
		<-finished
	}()
	server.notify()
	control := func(action string) (map[string]any, map[string]any) {
		code, body, _ := call(t, server, admin, http.MethodPost, "/api/router/"+action, nil)
		require.Equal(t, http.StatusOK, code, body)
		require.Equal(t, true, body["completed"])
		return body["router"].(map[string]any), body
	}
	saved := func() string {
		data, err := os.ReadFile(filepath.Join(server.options.ConfigPath, routerStateName))
		require.NoError(t, err)
		return string(data)
	}
	{
		code, body, _ := call(t, server, viewer, http.MethodPost, "/api/router/stop", nil)
		require.Equal(t, http.StatusForbidden, code)
		require.Equal(t, "access denied for role 'user'", body["error"])
		code, body, _ = call(t, server, admin, http.MethodPost, "/api/router/pause", nil)
		require.Equal(t, http.StatusNotFound, code)
		require.Equal(t, "unexpected router action 'pause'", body["error"])
	}
	state, body := control("stop")
	require.Equal(t, true, state["stopped"])
	require.Equal(t, false, state["running"])
	require.Empty(t, body["failure"])
	require.JSONEq(t, `{"running":false}`, saved())
	require.False(t, server.active())
	{
		code, body, _ := call(t, server, viewer, http.MethodGet, "/api/dashboard", nil)
		require.Equal(t, http.StatusOK, code)
		require.Equal(t, true, body["router"].(map[string]any)["stopped"])
		code, body, _ = call(t, server, admin, http.MethodGet, "/api/inbounds", nil)
		require.Equal(t, http.StatusOK, code)
		status := body["inbounds"].([]any)[0].(map[string]any)["status"].(map[string]any)
		require.Equal(t, "router is stopped", status["message"])
	}
	state, body = control("start")
	require.Equal(t, false, state["stopped"])
	require.Contains(t, body["failure"], "failed to check router configuration")
	require.JSONEq(t, `{"running":true}`, saved())
	require.True(t, server.active())
	state, body = control("restart")
	require.Equal(t, false, state["stopped"])
	require.Contains(t, body["failure"], "failed to check router configuration")
	require.JSONEq(t, `{"running":true}`, saved())
}

func TestServer_Routes(t *testing.T) {
	server := makeServer(t)
	admin := login(t, server, "admin", "secret123")
	for _, outbound := range []config.Outbound{{Type: config.TypeHost, Enabled: true},
		{Type: config.TypeHost, Enabled: true}} {
		code, _, _ := call(t, server, admin, http.MethodPost, "/api/outbounds", outbound)
		require.Equal(t, http.StatusOK, code)
	}
	code, body, _ := call(t, server, admin, http.MethodPost, "/api/fallbacks",
		config.Fallback{Enabled: true, Outbounds: []string{"HOST 1"}})
	require.Equal(t, http.StatusOK, code)
	require.Equal(t, "Fallback 1", body["id"])
	{
		code, _, _ := call(t, server, admin, http.MethodPost, "/api/fallbacks",
			config.Fallback{ID: "Second", Outbounds: []string{"HOST 2", "HOST 1"}})
		require.Equal(t, http.StatusOK, code)
		code, body, _ := call(t, server, admin, http.MethodPost, "/api/fallbacks",
			config.Fallback{Outbounds: []string{"missing"}})
		require.Equal(t, http.StatusBadRequest, code)
		require.Equal(t, "outbound 'missing' does not exist", body["error"])
		code, _, _ = call(t, server, admin, http.MethodPost, "/api/fallbacks", 5)
		require.Equal(t, http.StatusBadRequest, code)
		code, _, _ = call(t, server, admin, http.MethodPut, "/api/fallbacks/Second",
			config.Fallback{Enabled: true, Outbounds: []string{"HOST 2"}, Interval: 120})
		require.Equal(t, http.StatusOK, code)
		code, _, _ = call(t, server, admin, http.MethodPut, "/api/fallbacks/Second", 5)
		require.Equal(t, http.StatusBadRequest, code)
		code, _, _ = call(t, server, admin, http.MethodPost, "/api/fallbacks/Second/move",
			moveRequest{Delta: -1})
		require.Equal(t, http.StatusOK, code)
		code, _, _ = call(t, server, admin, http.MethodPost, "/api/fallbacks/Second/move", "x")
		require.Equal(t, http.StatusBadRequest, code)
		code, body, _ = call(t, server, admin, http.MethodGet, "/api/fallbacks", nil)
		require.Equal(t, http.StatusOK, code)
		list := body["list"].([]any)
		require.Equal(t, "Second", list[0].(map[string]any)["id"])
		require.Equal(t, 120.0, list[0].(map[string]any)["interval"])
	}
	keys := []string{}
	for _, route := range []config.Route{
		{ID: "corp", Directive: "DOMAIN-SUFFIX", Target: "Fallback 1", Enabled: true,
			Params: []string{"https://Corp.Test/path", ""}},
		{Directive: "DOMAIN", Target: "HOST 2", Enabled: true, Params: []string{"wiki.corp.test"}},
		{Directive: "IP-CIDR", Target: "REJECT", Enabled: true, Params: []string{"1.2.3.4:443"}}} {
		code, body, _ := call(t, server, admin, http.MethodPost, "/api/routes", route)
		require.Equal(t, http.StatusOK, code, body)
		keys = append(keys, body["key"].(string))
	}
	{
		code, body, _ := call(t, server, admin, http.MethodPost, "/api/routes",
			config.Route{Directive: "DOMAIN", Target: "missing", Params: []string{"a.test"}})
		require.Equal(t, http.StatusBadRequest, code)
		require.Equal(t, "target 'missing' does not exist", body["error"])
		code, _, _ = call(t, server, admin, http.MethodPost, "/api/routes", 5)
		require.Equal(t, http.StatusBadRequest, code)
		code, body, _ = call(t, server, admin, http.MethodPost, "/api/routes/preview",
			config.Route{Directive: "IP-CIDR", Target: "HOST 1",
				Params: []string{"10.1.2.3:8080", "192.168.0.1"}})
		require.Equal(t, http.StatusOK, code)
		require.Equal(t, []any{"AND,((IP-CIDR,10.1.2.3/32),(DST-PORT,8080)),HOST 1",
			"IP-CIDR,192.168.0.1/32,HOST 1"}, body["lines"])
		require.Equal(t, []any{"10.1.2.3/32:8080", "192.168.0.1/32"}, body["params"])
		code, body, _ = call(t, server, admin, http.MethodPost, "/api/routes/preview",
			config.Route{Directive: "DOMAIN", Target: "HOST 1",
				Params: []string{"# corporate", "Wiki.Corp.Test", " # off.test"}})
		require.Equal(t, http.StatusOK, code)
		require.Equal(t, []any{"DOMAIN,wiki.corp.test,HOST 1"}, body["lines"])
		require.Equal(t, []any{"# corporate", "wiki.corp.test", "# off.test"}, body["params"])
		code, body, _ = call(t, server, admin, http.MethodPost, "/api/routes/preview",
			config.Route{Directive: "DOMAIN", Params: []string{"bad domain"}})
		require.Equal(t, http.StatusBadRequest, code)
		require.Contains(t, body["error"], "failed to parse line 1")
		code, _, _ = call(t, server, admin, http.MethodPost, "/api/routes/preview", 5)
		require.Equal(t, http.StatusBadRequest, code)
	}
	{
		code, _, _ := call(t, server, admin, http.MethodPut, "/api/routes/default",
			targetRequest{Target: "Second"})
		require.Equal(t, http.StatusOK, code)
		code, body, _ := call(t, server, admin, http.MethodPut, "/api/routes/default",
			targetRequest{Target: "missing"})
		require.Equal(t, http.StatusBadRequest, code)
		require.Contains(t, body["error"], "default target 'missing' does not exist")
		code, _, _ = call(t, server, admin, http.MethodPut, "/api/routes/default", 5)
		require.Equal(t, http.StatusBadRequest, code)
		code, _, _ = call(t, server, admin, http.MethodPost, "/api/routes/"+keys[2]+"/move",
			moveRequest{Delta: -1})
		require.Equal(t, http.StatusOK, code)
		code, _, _ = call(t, server, admin, http.MethodPost, "/api/routes/"+keys[2]+"/move", "x")
		require.Equal(t, http.StatusBadRequest, code)
		code, _, _ = call(t, server, admin, http.MethodPut, "/api/routes/"+keys[1],
			config.Route{Directive: "DOMAIN", Target: "HOST 2", Enabled: true,
				Params: []string{"wiki.corp.test", "corp.test"}})
		require.Equal(t, http.StatusOK, code)
		code, _, _ = call(t, server, admin, http.MethodPut, "/api/routes/"+keys[1], 5)
		require.Equal(t, http.StatusBadRequest, code)
		server.synchronize()
		code, body, _ = call(t, server, admin, http.MethodGet, "/api/routes", nil)
		require.Equal(t, http.StatusOK, code)
		require.Equal(t, "Second", body["default_target"])
		require.Contains(t, body["directives"], "GEOSITE")
		require.Contains(t, body["failure"], "failed to check router configuration")
		routes := body["routes"].([]any)
		require.Len(t, routes, 3)
		require.Equal(t, keys[2], routes[1].(map[string]any)["key"])
		require.Equal(t, []any{"corp.test"}, routes[0].(map[string]any)["params"])
		warnings := body["warnings"].([]any)
		require.Len(t, warnings, 2)
		require.Contains(t, warnings[0].(map[string]any)["message"],
			"DOMAIN-SUFFIX 'corp.test' in 'corp' covers DOMAIN 'wiki.corp.test' in 'Route 1'")
	}
	{
		code, body, _ := call(t, server, admin, http.MethodGet, "/api/router/config", nil)
		require.Equal(t, http.StatusOK, code)
		require.Equal(t, "", body["config"])
		server.tracker.Observe("[TCP] dial HOST 1 (match Match/) 10.0.0.1:1 --> a.test:80 " +
			"error: connect: connection refused")
		code, body, _ = call(t, server, admin, http.MethodGet, "/api/dashboard", nil)
		require.Equal(t, http.StatusOK, code)
		require.Len(t, body["refused"], 1)
		require.Equal(t, 4.0, body["counts"].(map[string]any)["rules"])
		code, _, _ = call(t, server, admin, http.MethodDelete, "/api/refused", nil)
		require.Equal(t, http.StatusOK, code)
		code, body, _ = call(t, server, admin, http.MethodGet, "/api/dashboard", nil)
		require.Equal(t, http.StatusOK, code)
		require.Empty(t, body["refused"])
	}
	{
		code, _, _ := call(t, server, admin, http.MethodDelete, "/api/routes/"+keys[0], nil)
		require.Equal(t, http.StatusOK, code)
		code, body, _ := call(t, server, admin, http.MethodDelete, "/api/routes/"+keys[0], nil)
		require.Equal(t, http.StatusBadRequest, code)
		require.Equal(t, "route '"+keys[0]+"' does not exist", body["error"])
		code, _, _ = call(t, server, admin, http.MethodDelete, "/api/fallbacks/Second", nil)
		require.Equal(t, http.StatusOK, code)
		snapshot := server.store.Snapshot()
		require.Equal(t, config.TargetDirect, snapshot.Settings.DefaultTarget)
		require.Len(t, snapshot.Routes, 2)
	}
}

func TestServer_Setup(t *testing.T) {
	directory := t.TempDir()
	tool := filepath.Join(directory, "ip")
	require.NoError(t, os.WriteFile(tool, []byte("#!/bin/bash\nexit 1\n"), 0o700))
	t.Setenv("PROXIMITY_ADMIN_PASSWORD", "")
	server, err := New(Options{Version: "test", ConfigPath: filepath.Join(directory, "config"),
		RunPath: filepath.Join(directory, "run"), MihomoBinary: "/bin/false", HostNetwork: true,
		Tools: link.Tools{IP: tool}, Logf: t.Logf})
	require.NoError(t, err)
	t.Cleanup(server.manager.Close)
	code, body, _ := call(t, server, nil, http.MethodGet, "/api/session", nil)
	require.Equal(t, http.StatusOK, code)
	require.Equal(t, true, body["setup"])
	require.Equal(t, true, body["host_network"])
	require.NoFileExists(t, filepath.Join(directory, "config", "initial_admin_password.txt"))
	{
		code, body, cookie := call(t, server, nil, http.MethodPost, "/api/setup",
			setupRequest{Username: "owner", Password: "secret123", Confirm: "secret124"})
		require.Equal(t, http.StatusBadRequest, code)
		require.Equal(t, "passwords do not match", body["error"])
		require.Nil(t, cookie)
		code, body, _ = call(t, server, nil, http.MethodPost, "/api/setup",
			setupRequest{Username: "owner", Password: "1", Confirm: "1"})
		require.Equal(t, http.StatusBadRequest, code)
		require.Contains(t, body["error"], "invalid password length (1)")
		code, body, _ = call(t, server, nil, http.MethodPost, "/api/setup",
			setupRequest{Username: "Bad Name", Password: "secret123", Confirm: "secret123"})
		require.Equal(t, http.StatusBadRequest, code)
		require.Contains(t, body["error"], "invalid user name 'Bad Name'")
		code, _, _ = call(t, server, nil, http.MethodPost, "/api/setup", 5)
		require.Equal(t, http.StatusBadRequest, code)
		require.Empty(t, server.store.Snapshot().Users)
	}
	{
		code, _, cookie := call(t, server, nil, http.MethodPost, "/api/setup",
			setupRequest{Username: "owner", Password: "secret123", Confirm: "secret123"})
		require.Equal(t, http.StatusOK, code)
		require.NotNil(t, cookie)
		code, body, _ := call(t, server, cookie, http.MethodGet, "/api/session", nil)
		require.Equal(t, http.StatusOK, code)
		require.Equal(t, "owner", body["user"])
		require.Equal(t, "administrator", body["role"])
		require.Equal(t, false, body["setup"])
		code, body, _ = call(t, server, nil, http.MethodPost, "/api/setup",
			setupRequest{Username: "second", Password: "secret123", Confirm: "secret123"})
		require.Equal(t, http.StatusForbidden, code)
		require.Equal(t, "administrator already exists", body["error"])
		login(t, server, "owner", "secret123")
		code, body, _ = call(t, server, cookie, http.MethodPost, "/api/users",
			userRequest{Name: "viewer", Role: config.RoleUser, Password: "viewer123",
				Confirm: "other"})
		require.Equal(t, http.StatusBadRequest, code)
		require.Equal(t, "passwords do not match", body["error"])
		code, body, _ = call(t, server, cookie, http.MethodPut, "/api/users/owner",
			userRequest{Password: "viewer123"})
		require.Equal(t, "passwords do not match", body["error"])
		require.Equal(t, http.StatusBadRequest, code)
		code, body, _ = call(t, server, cookie, http.MethodPost, "/api/password",
			passwordRequest{Current: "secret123", Password: "secret456", Confirm: "secret457"})
		require.Equal(t, "passwords do not match", body["error"])
		require.Equal(t, http.StatusBadRequest, code)
	}
	{
		server.synchronize()
		require.False(t, server.capturing())
		code, body, _ := call(t, server, nil, http.MethodGet, "/api/dashboard", nil)
		require.Equal(t, http.StatusOK, code)
		require.Equal(t, false, body["capture"])
	}
}

func TestServer_SystemDNS(t *testing.T) {
	server := makeServer(t)
	directory := t.TempDir()
	stub, resolved := filepath.Join(directory, "stub.conf"), filepath.Join(directory, "resolved.conf")
	require.NoError(t, os.WriteFile(stub, []byte("nameserver 127.0.0.53\n"), 0o600))
	server.options.Tools.ResolvConf = []string{stub, resolved}
	messages := make(chan string, 64)
	server.options.Logf = func(format string, arguments ...any) {
		if message := fmt.Sprintf(format, arguments...); strings.HasPrefix(message,
			"DNS servers of the host: ") {
			messages <- message
		}
	}
	server.watchSystem()
	require.Empty(t, server.dirty)
	server.options.HostNetwork = true
	server.watchSystem()
	require.Empty(t, server.dirty)
	require.NoError(t, os.WriteFile(resolved, []byte("nameserver 192.0.2.53\n"), 0o600))
	server.watchSystem()
	require.Len(t, server.dirty, 1)
	<-server.dirty
	server.mutex.Lock()
	server.running = false
	server.mutex.Unlock()
	server.synchronize()
	require.Equal(t, []string{"192.0.2.53"}, server.system)
	require.Equal(t, resolved, server.source)
	require.Equal(t, "DNS servers of the host: 192.0.2.53 (from "+resolved+")", <-messages)
	server.watchSystem()
	require.Empty(t, server.dirty)
	server.synchronize()
	require.Empty(t, messages)
	{
		require.NoError(t, os.WriteFile(stub, []byte("nameserver 192.0.2.53\n"), 0o600))
		server.watchSystem()
		require.Len(t, server.dirty, 1)
		<-server.dirty
		server.synchronize()
		require.Equal(t, stub, server.source)
		require.Equal(t, "DNS servers of the host: 192.0.2.53 (from "+stub+")", <-messages)
	}
	{
		require.NoError(t, os.Remove(stub))
		require.NoError(t, os.Remove(resolved))
		server.synchronize()
		require.Equal(t, []string{}, server.system)
		require.Empty(t, server.source)
		require.Equal(t, "DNS servers of the host: none (no usable server in "+stub+", "+
			resolved+")", <-messages)
		require.NoError(t, os.WriteFile(resolved, []byte("nameserver 192.0.2.53\n"), 0o600))
		server.synchronize()
		require.Equal(t, "DNS servers of the host: 192.0.2.53 (from "+resolved+")", <-messages)
	}
	{
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		result := server.inspect(ctx, toolRequest{Host: "name.test", Port: 443})
		require.Len(t, result.Outbounds, 1)
		require.Equal(t, config.TargetDirect, result.Outbounds[0].ID)
		require.Len(t, result.Outbounds[0].Resolvers, 1)
		require.Equal(t, "192.0.2.53", result.Outbounds[0].Resolvers[0].Server)
	}
	{
		require.NoError(t, server.store.Update(func(config *config.Config) error {
			config.Settings.Capture = false
			return nil
		}))
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		result := server.inspect(ctx, toolRequest{Host: "localhost", Port: 443})
		require.Equal(t, systemResolver, result.Outbounds[0].Resolvers[0].Server)
		require.Contains(t, result.Outbounds[0].Resolvers[0].Addresses, "127.0.0.1")
	}
}

func TestServer_SystemLog(t *testing.T) {
	server := makeServer(t)
	admin := login(t, server, "admin", "secret123")
	code, body, _ := call(t, server, admin, http.MethodPost, "/api/users",
		userRequest{Name: "viewer", Password: "viewer123", Confirm: "viewer123",
			Role: config.RoleUser})
	require.Equal(t, http.StatusOK, code, body)
	viewer := login(t, server, "viewer", "viewer123")
	code, _, _ = call(t, server, nil, http.MethodGet, "/api/log", nil)
	require.Equal(t, http.StatusUnauthorized, code)
	code, _, _ = call(t, server, viewer, http.MethodGet, "/api/log", nil)
	require.Equal(t, http.StatusForbidden, code)
	code, body, _ = call(t, server, admin, http.MethodGet, "/api/log", nil)
	require.Equal(t, http.StatusOK, code)
	lines := body["lines"].([]any)
	require.NotEmpty(t, lines)
	require.Regexp(t, `^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2} `, lines[0])
	require.Contains(t, lines[0], "created administrator 'admin'")
	code, _, _ = call(t, server, viewer, http.MethodDelete, "/api/log", nil)
	require.Equal(t, http.StatusForbidden, code)
	code, body, _ = call(t, server, admin, http.MethodDelete, "/api/log", nil)
	require.Equal(t, http.StatusOK, code, body)
	require.Equal(t, true, body["ok"])
	code, body, _ = call(t, server, admin, http.MethodGet, "/api/log", nil)
	require.Equal(t, http.StatusOK, code)
	require.Len(t, body["lines"], 1)
	require.Contains(t, body["lines"].([]any)[0], "system log cleared by 'admin'")
	{
		messages := []string{}
		journal := makeServerJournal(func(format string, arguments ...any) {
			messages = append(messages, fmt.Sprintf(format, arguments...))
		}, 3)
		for index := range 5 {
			journal.record("line %v", index)
		}
		lines := journal.snapshot()
		require.Len(t, lines, 3)
		require.True(t, strings.HasSuffix(lines[0], " line 2"))
		require.True(t, strings.HasSuffix(lines[2], " line 4"))
		require.Equal(t, []string{"line 0", "line 1", "line 2", "line 3", "line 4"}, messages)
	}
	{
		journal := makeServerJournal(nil, 3)
		journal.record("quiet")
		require.Len(t, journal.snapshot(), 1)
		journal.clear()
		require.Empty(t, journal.snapshot())
	}
}

func TestServer_Time(t *testing.T) {
	server := makeServer(t)
	admin := login(t, server, "admin", "secret123")
	server.clock.Apply(server.clockOptions(server.store.Snapshot().Settings))
	code, _, _ := call(t, server, nil, http.MethodGet, "/api/time", nil)
	require.Equal(t, http.StatusUnauthorized, code)
	code, body, _ := call(t, server, admin, http.MethodPost, "/api/time/check", nil)
	require.Equal(t, http.StatusOK, code)
	require.Equal(t, "host", body["state"])
	require.Equal(t, 250.0, body["offset"])
	code, body, _ = call(t, server, admin, http.MethodGet, "/api/time", nil)
	require.Equal(t, http.StatusOK, code)
	require.Equal(t, "host clock is accurate: 250ms from 'time.google.com'", body["message"])
	require.True(t, slices.ContainsFunc(server.journal.snapshot(), func(line string) bool {
		return strings.HasSuffix(line, " time: host clock is accurate: 250ms from 'time.google.com'")
	}))
	{
		settings := config.Default().Settings
		options := server.clockOptions(settings)
		require.Equal(t, []string{"time.cloudflare.com", "time.google.com", "pool.ntp.org"},
			options.Servers)
		require.Equal(t, []time.Duration{time.Second, time.Hour, time.Minute},
			[]time.Duration{options.Tolerance, options.Interval, options.Wait})
		require.Zero(t, options.Mark)
		server.options.HostNetwork = true
		settings.TimeManual, settings.TimeServers, settings.TimeWait = true, []string{"ntp.test"}, 5
		options = server.clockOptions(settings)
		require.Equal(t, []string{"ntp.test"}, options.Servers)
		require.Equal(t, 5*time.Second, options.Wait)
		require.Equal(t, link.CaptureMark, options.Mark)
		require.False(t, options.Disabled)
		settings.TimeCheckOff = true
		require.True(t, server.clockOptions(settings).Disabled)
	}
	{
		inbound := config.Inbound{Type: config.TypeOpenVPN, Enabled: true, Anonymous: true}
		code, body, _ := call(t, server, admin, http.MethodPost, "/api/inbounds", inbound)
		require.Equal(t, http.StatusOK, code, body)
		certificate := server.store.Snapshot().Inbounds[0].OpenVPN.Certificate
		block, _ := pem.Decode([]byte(certificate))
		parsed, err := x509.ParseCertificate(block.Bytes)
		require.NoError(t, err)
		require.WithinDuration(t, time.Now().Add(-time.Hour), parsed.NotBefore, time.Hour)
	}
}

func TestServer_Trace(t *testing.T) {
	server := makeServer(t)
	admin := login(t, server, "admin", "secret123")
	for _, outbound := range []config.Outbound{
		{ID: "Quiet", Type: config.TypeHost, Enabled: true},
		{ID: "Loud", Type: config.TypeHost, Enabled: true, Verbose: true}} {
		code, _, _ := call(t, server, admin, http.MethodPost, "/api/outbounds", outbound)
		require.Equal(t, http.StatusOK, code)
	}
	code, _, _ := call(t, server, admin, http.MethodPost, "/api/inbounds", config.Inbound{
		ID: "Team", Type: config.TypeSocks5, Enabled: true, Verbose: true, Anonymous: true,
		Outbound: config.ViaRouter, Socks5: &config.Socks5Server{Listen: config.ListenAny}})
	require.Equal(t, http.StatusOK, code)
	server.synchronize()
	require.True(t, server.store.Snapshot().Outbounds[1].Verbose)
	loud := router.Connection{ID: "1", Upload: 2048, Download: 3 << 20, Chains: []string{"Loud"},
		Rule: "Match", Metadata: router.Metadata{Network: "tcp", Source: "127.0.0.1",
			SourcePort: "40000", Destination: "192.0.2.10", Port: "443", Host: "a.test"}}
	quiet := router.Connection{ID: "2", Chains: []string{"Quiet"}, Rule: "Match",
		Metadata: router.Metadata{Network: "tcp", Inbound: "Team", Source: "127.0.0.1",
			SourcePort: "40001", Destination: "192.0.2.11", Port: "80"}}
	other := router.Connection{ID: "3", Chains: []string{"Quiet"}, Rule: "Match",
		Metadata: router.Metadata{Network: "tcp", Inbound: "DEFAULT-MIXED"}}
	server.trace(router.Connections{Items: []router.Connection{loud, quiet, other}})
	require.Len(t, server.traced, 2)
	server.trace(router.Connections{Items: []router.Connection{loud}})
	server.trace(router.Connections{})
	require.Empty(t, server.traced)
	outbound := strings.Join(server.manager.Log("Loud"), "\n")
	require.Contains(t, outbound, "debug: connection tcp 127.0.0.1:40000 -> a.test:443 "+
		"(192.0.2.10), rule Match, chain Loud")
	require.Contains(t, outbound, "s, sent 2.0 KB, received 3.0 MB: tcp 127.0.0.1:40000")
	require.NotContains(t, strings.Join(server.manager.Log("Quiet"), "\n"), "debug:")
	inbound := strings.Join(server.manager.InboundLog("Team"), "\n")
	require.Contains(t, inbound, "debug: connection tcp 127.0.0.1:40001 -> 192.0.2.11:80, "+
		"rule Match, chain Quiet")
	require.Contains(t, inbound, "debug: closed after ")
	require.Equal(t, "512 B", traceSize(512))
}

func TestStatic_Files(t *testing.T) {
	server := makeServer(t)
	dist := fstest.MapFS{"dist/index.html": {Data: []byte(`<div id="app"></div>`)},
		"dist/favicon.svg":       {Data: []byte("<svg></svg>")},
		"dist/assets/index-1.js": {Data: []byte("console.log(1)")}}
	serve := func(handler http.Handler, path string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		return recorder
	}
	handler := server.static(dist)
	{
		recorder := serve(handler, "/")
		require.Equal(t, http.StatusOK, recorder.Code)
		require.Equal(t, "no-cache", recorder.Header().Get("Cache-Control"))
		require.Contains(t, recorder.Body.String(), "<div id=\"app\">")
	}
	{
		recorder := serve(handler, "/unknown/page")
		require.Equal(t, http.StatusOK, recorder.Code)
		require.Equal(t, "no-cache", recorder.Header().Get("Cache-Control"))
		require.Contains(t, recorder.Body.String(), "<div id=\"app\">")
	}
	{
		recorder := serve(handler, "/favicon.svg")
		require.Equal(t, http.StatusOK, recorder.Code)
		require.Empty(t, recorder.Header().Get("Cache-Control"))
		require.Contains(t, recorder.Body.String(), "<svg")
	}
	{
		recorder := serve(handler, "/assets/index-1.js")
		require.Equal(t, http.StatusOK, recorder.Code)
		require.Equal(t, "public, max-age=31536000, immutable",
			recorder.Header().Get("Cache-Control"))
	}
	{
		recorder := serve(server.mux, "/api/unknown")
		require.Equal(t, http.StatusNotFound, recorder.Code)
		require.Equal(t, http.StatusNotFound, serve(handler, "/api/unknown").Code)
	}
	{
		recorder := serve(server.static(fstest.MapFS{"dist/.gitkeep": {}}), "/")
		require.Equal(t, http.StatusServiceUnavailable, recorder.Code)
		require.Contains(t, recorder.Body.String(), "web UI is not built")
		_, err := fs.Stat(web.Dist, "dist")
		require.NoError(t, err)
	}
}

func TestStatic_Gzip(t *testing.T) {
	server := makeServer(t)
	handler := server.static(fstest.MapFS{"dist/index.html": {Data: []byte(`<div id="app"></div>`)},
		"dist/assets/index-1.js":    {Data: []byte("console.log(1)")},
		"dist/assets/index-1.js.gz": {Data: []byte("packed")},
		"dist/assets/index-1.css":   {Data: []byte("body{}")}})
	serve := func(path, encoding string) *httptest.ResponseRecorder {
		recorder, request := httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, path, nil)
		request.Header.Set("Accept-Encoding", encoding)
		handler.ServeHTTP(recorder, request)
		return recorder
	}
	for _, encoding := range []string{"gzip, deflate, br", "br;q=1.0, gzip;q=0.8", "GZIP ,gzip"} {
		recorder := serve("/assets/index-1.js", encoding)
		require.Equal(t, http.StatusOK, recorder.Code)
		require.Equal(t, "gzip", recorder.Header().Get("Content-Encoding"))
		require.Equal(t, "Accept-Encoding", recorder.Header().Get("Vary"))
		require.Equal(t, "text/javascript; charset=utf-8", recorder.Header().Get("Content-Type"))
		require.Equal(t, "public, max-age=31536000, immutable",
			recorder.Header().Get("Cache-Control"))
		require.Equal(t, "packed", recorder.Body.String())
	}
	for _, encoding := range []string{"", "br", "gzip;q=0", "gzip; q=0.0", "gzip;q=bad", "*"} {
		recorder := serve("/assets/index-1.js", encoding)
		require.Equal(t, http.StatusOK, recorder.Code)
		require.Empty(t, recorder.Header().Get("Content-Encoding"))
		require.Equal(t, "Accept-Encoding", recorder.Header().Get("Vary"))
		require.Equal(t, "console.log(1)", recorder.Body.String())
	}
	{
		recorder := serve("/assets/index-1.css", "gzip")
		require.Equal(t, http.StatusOK, recorder.Code)
		require.Empty(t, recorder.Header().Get("Content-Encoding"))
		require.Empty(t, recorder.Header().Get("Vary"))
		require.Equal(t, "body{}", recorder.Body.String())
	}
	{
		recorder := serve("/", "gzip")
		require.Equal(t, http.StatusOK, recorder.Code)
		require.Empty(t, recorder.Header().Get("Content-Encoding"))
		require.Contains(t, recorder.Body.String(), "<div id=\"app\">")
	}
}

func upload(t *testing.T, server *Server, cookie *http.Cookie, body string) (int, map[string]any) {
	request := httptest.NewRequest(http.MethodPost, "/api/static/files", strings.NewReader(body))
	request.Header.Set("X-Requested-With", "test")
	request.AddCookie(cookie)
	recorder := httptest.NewRecorder()
	server.mux.ServeHTTP(recorder, request)
	result := map[string]any{}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &result))
	return recorder.Code, result
}

func fetchRaw(server *Server, cookie *http.Cookie, path string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, path, nil)
	if cookie != nil {
		request.AddCookie(cookie)
	}
	recorder := httptest.NewRecorder()
	server.mux.ServeHTTP(recorder, request)
	return recorder
}

func TestServer_Static(t *testing.T) {
	server := makeServer(t)
	admin := login(t, server, "admin", "secret123")
	code, stored := upload(t, server, admin, "<h1>stub</h1>")
	require.Equal(t, http.StatusOK, code)
	hash := stored["hash"].(string)
	require.Equal(t, 13.0, stored["size"])
	site := func(id string, hash string, size int64) config.Static {
		return config.Static{ID: id, Enabled: true, Hosts: []string{"stub.test"},
			Files: []config.StaticFile{{Path: "/", Hash: hash, Size: size}}}
	}
	code, body, _ := call(t, server, admin, http.MethodPost, "/api/statics",
		site("", strings.Repeat("e", 64), 1))
	require.Equal(t, http.StatusBadRequest, code)
	require.Equal(t, "body of '/' does not exist: upload the file again", body["error"])
	code, body, _ = call(t, server, admin, http.MethodPost, "/api/statics",
		site("", "../bad", 1))
	require.Equal(t, http.StatusBadRequest, code)
	require.Equal(t, "invalid content hash of '/'", body["error"])
	code, body, _ = call(t, server, admin, http.MethodPost, "/api/statics", site("", hash, 99))
	require.Equal(t, http.StatusOK, code, body)
	require.Equal(t, "Site 1", body["id"])
	snapshot := server.store.Snapshot()
	require.Equal(t, int64(13), snapshot.Statics[0].Files[0].Size, "the size comes from the store")
	require.Equal(t, "Routes of Site 1", snapshot.Routes[0].ID)
	code, body, _ = call(t, server, admin, http.MethodPut, "/api/statics/Site%201",
		site("Site 1", strings.Repeat("e", 64), 1))
	require.Equal(t, http.StatusBadRequest, code)
	code, body, _ = call(t, server, admin, http.MethodPost, "/api/statics", config.Static{
		ID: "Other", Hosts: []string{"other.test"}})
	require.Equal(t, http.StatusOK, code, body)
	code, body, _ = call(t, server, admin, http.MethodPost, "/api/statics/Other/move",
		moveRequest{Delta: -1})
	require.Equal(t, http.StatusOK, code, body)
	require.Equal(t, "Other", server.store.Snapshot().Statics[0].ID)
	code, body, _ = call(t, server, admin, http.MethodPost, "/api/statics/Other/move",
		map[string]string{"delta": "x"})
	require.Equal(t, http.StatusBadRequest, code)
	code, body, _ = call(t, server, admin, http.MethodPut, "/api/statics/Site%201",
		site("Stub", hash, 1))
	require.Equal(t, http.StatusOK, code, body)
	code, body, _ = call(t, server, admin, http.MethodPut, "/api/statics/Stub", "bad")
	require.Equal(t, http.StatusBadRequest, code)
	code, body, _ = call(t, server, admin, http.MethodPost, "/api/statics", "bad")
	require.Equal(t, http.StatusBadRequest, code)
	code, body, _ = call(t, server, admin, http.MethodPost, "/api/statics",
		config.Static{ID: "Stub"})
	require.Equal(t, http.StatusBadRequest, code)
	code, body, _ = call(t, server, admin, http.MethodGet, "/api/statics", nil)
	require.Equal(t, http.StatusOK, code)
	statics := body["statics"].([]any)
	require.Len(t, statics, 2)
	first, second := statics[0].(map[string]any), statics[1].(map[string]any)
	require.Equal(t, "Other", first["id"])
	require.False(t, first["route"].(map[string]any)["enabled"].(bool))
	require.Equal(t, "Stub", second["id"])
	require.Equal(t, "Routes of Stub", second["route"].(map[string]any)["id"])
	require.Equal(t, map[string]any{"requests": 0.0, "errors": 0.0, "bytes": 0.0, "refused": 0.0,
		"last": 0.0}, second["statistics"])
	code, body, _ = call(t, server, admin, http.MethodGet, "/api/targets", nil)
	require.Equal(t, http.StatusOK, code)
	require.Contains(t, body["list"], map[string]any{"id": "Stub", "kind": "static", "enabled": true,
		"state": "up"})
	require.Contains(t, body["list"], map[string]any{"id": "Other", "kind": "static",
		"enabled": false, "state": "disabled"})
	code, body, _ = call(t, server, admin, http.MethodDelete, "/api/statics/Stub/statistics", nil)
	require.Equal(t, http.StatusOK, code, body)
	code, body, _ = call(t, server, admin, http.MethodDelete, "/api/statics/None/statistics", nil)
	require.Equal(t, http.StatusNotFound, code)
	code, body, _ = call(t, server, admin, http.MethodDelete, "/api/statics/Other", nil)
	require.Equal(t, http.StatusOK, code, body)
	require.Len(t, server.store.Snapshot().Statics, 1)
	recorder := fetchRaw(server, admin, "/api/static/files/"+hash)
	require.Equal(t, http.StatusOK, recorder.Code)
	require.Equal(t, "<h1>stub</h1>", recorder.Body.String())
	recorder = fetchRaw(server, admin, "/api/static/files/"+strings.Repeat("e", 64))
	require.Equal(t, http.StatusNotFound, recorder.Code)
	recorder = fetchRaw(server, admin, "/api/static/files/bad")
	require.Equal(t, http.StatusBadRequest, recorder.Code)
	recorder = fetchRaw(server, admin, "/api/static/ca")
	require.Equal(t, http.StatusOK, recorder.Code)
	require.Contains(t, recorder.Body.String(), "BEGIN CERTIFICATE")
	require.Equal(t, http.StatusUnauthorized, fetchRaw(server, nil, "/api/static/ca").Code)
	code, exported, _ := call(t, server, admin, http.MethodGet, "/api/backup", nil)
	require.Equal(t, http.StatusOK, code)
	require.Equal(t, map[string]any{hash: "PGgxPnN0dWI8L2gxPg=="}, exported["files"])
	{
		other := makeServer(t)
		admin := login(t, other, "admin", "secret123")
		damaged := maps.Clone(exported)
		damaged["files"] = map[string]any{hash: "AAAA"}
		code, body, _ := call(t, other, admin, http.MethodPost, "/api/backup", damaged)
		require.Equal(t, http.StatusBadRequest, code)
		require.Equal(t, "file '"+hash+"' of static sites is damaged", body["error"])
		damaged["files"] = map[string]any{hash: "***"}
		code, body, _ = call(t, other, admin, http.MethodPost, "/api/backup", damaged)
		require.Equal(t, http.StatusBadRequest, code)
		require.Contains(t, body["error"], "failed to decode file")
		code, body, _ = call(t, other, admin, http.MethodPost, "/api/backup", exported)
		require.Equal(t, http.StatusOK, code, body)
		data, err := other.sites.Read(hash)
		require.NoError(t, err)
		require.Equal(t, "<h1>stub</h1>", string(data))
		require.NoError(t, os.Remove(filepath.Join(other.sites.Folder(), "files", hash)))
		code, exported, _ = call(t, other, admin, http.MethodGet, "/api/backup", nil)
		require.Equal(t, http.StatusOK, code)
		require.NotContains(t, exported, "files", "a missing body is left out")
	}
	code, _, _ = call(t, server, admin, http.MethodPost, "/api/users", userRequest{Name: "viewer",
		Role: config.RoleUser, Password: "viewer123", Confirm: "viewer123"})
	require.Equal(t, http.StatusOK, code)
	viewer := login(t, server, "viewer", "viewer123")
	code, _ = upload(t, server, viewer, "x")
	require.Equal(t, http.StatusForbidden, code)
	require.Equal(t, http.StatusForbidden, fetchRaw(server, viewer, "/api/static/files/"+hash).Code)
	require.Equal(t, http.StatusOK, fetchRaw(server, viewer, "/api/static/ca").Code)
}
