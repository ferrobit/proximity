package sites

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"proximity/internal/config"
)

func makeServer(t *testing.T) *Server {
	server, err := New(t.TempDir(), t.Logf)
	require.NoError(t, err)
	t.Cleanup(server.Close)
	return server
}

func store(t *testing.T, server *Server, text string) string {
	hash, size, err := server.Store(strings.NewReader(text))
	require.NoError(t, err)
	require.Equal(t, int64(len(text)), size)
	return hash
}

// NOTE: A request as mihomo sends it: CONNECT with the user of the outbound, then the request
// itself through the tunnel, plain or in TLS.
func fetch(t *testing.T, server *Server, user string, target string, secure *x509.CertPool,
	request string) (*http.Response, string) {
	conn, err := net.Dial("tcp", server.Address())
	require.NoError(t, err)
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	credentials := base64.StdEncoding.EncodeToString([]byte(user + ":" + server.Secret()))
	fmt.Fprintf(conn, "CONNECT %v HTTP/1.1\r\nHost: %v\r\nProxy-Authorization: Basic %v\r\n\r\n",
		target, target, credentials)
	reader := bufio.NewReader(conn)
	response, err := http.ReadResponse(reader, nil)
	require.NoError(t, err)
	if response.StatusCode != http.StatusOK {
		return response, ""
	}
	var tunnel io.ReadWriter = struct {
		io.Reader
		io.Writer
	}{reader, conn}
	if secure != nil {
		name, _, _ := net.SplitHostPort(target)
		client := tls.Client(&readConn{Conn: conn, reader: reader}, &tls.Config{RootCAs: secure,
			ServerName: name})
		require.NoError(t, client.Handshake())
		tunnel, reader = client, bufio.NewReader(client)
	}
	_, err = io.WriteString(tunnel, request)
	require.NoError(t, err)
	parsed, err := http.ReadRequest(bufio.NewReader(strings.NewReader(request)))
	require.NoError(t, err)
	response, err = http.ReadResponse(reader, parsed)
	require.NoError(t, err)
	body, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	return response, string(body)
}

type readConn struct {
	net.Conn
	reader io.Reader
}

func (conn *readConn) Read(buffer []byte) (int, error) {
	return conn.reader.Read(buffer)
}

func get(host string, path string) string {
	return "GET " + path + " HTTP/1.1\r\nHost: " + host + "\r\nConnection: close\r\n\r\n"
}

func TestServer_Serves(t *testing.T) {
	server := makeServer(t)
	index, page, stub := store(t, server, "<h1>A</h1>"), store(t, server, "page"),
		store(t, server, `{"ok":false}`)
	other := store(t, server, "other")
	server.Apply([]config.Static{{ID: "A", Enabled: true, HTTPS: true,
		Hosts: []string{"a.test", "*.a.test"}, Files: []config.StaticFile{
			{Path: "/", Status: 200, Hash: index}, {Path: "/docs/index.html", Status: 200,
				Hash: page},
			{Path: "/api", Type: "application/json", Status: 503, Hash: stub, Size: 12}}},
		{ID: "Any", Enabled: true, HTTPS: true, Hosts: []string{"*"}, Files: []config.StaticFile{
			{Path: "*", Status: 200, Hash: other}}},
		{ID: "Off", Hosts: []string{"off.test"}}})
	response, body := fetch(t, server, "A", "a.test:80", nil, get("a.test", "/"))
	require.Equal(t, http.StatusOK, response.StatusCode)
	require.Equal(t, "<h1>A</h1>", body)
	require.Equal(t, "text/html; charset=utf-8", response.Header.Get("Content-Type"))
	for _, path := range []string{"/docs", "/docs/", "/docs/index.html"} {
		response, body = fetch(t, server, "A", "a.test:80", nil, get("www.a.test:80", path))
		require.Equal(t, "page", body, path)
	}
	response, body = fetch(t, server, "A", "a.test:80", nil, get("a.test", "/api"))
	require.Equal(t, http.StatusServiceUnavailable, response.StatusCode)
	require.Equal(t, `{"ok":false}`, body)
	require.Equal(t, "application/json", response.Header.Get("Content-Type"))
	response, _ = fetch(t, server, "A", "a.test:80", nil, get("a.test", "/missing"))
	require.Equal(t, http.StatusNotFound, response.StatusCode)
	response, body = fetch(t, server, "A", "b.test:80", nil, get("b.test", "/any/path"))
	require.Equal(t, "other", body)
	response, body = fetch(t, server, "Any", "a.test:80", nil, get("a.test", "/"))
	require.Equal(t, "<h1>A</h1>", body, "the host picks the site, not the user")
	response, body = fetch(t, server, "A", "a.test:80", nil, "GET / HTTP/1.0\r\n\r\n")
	require.Equal(t, "<h1>A</h1>", body, "the target of CONNECT stands in for Host")
	response, _ = fetch(t, server, "Off", "a.test:80", nil, get("a.test", "/"))
	require.Equal(t, http.StatusBadGateway, response.StatusCode, "disabled site")
	response, _ = fetch(t, server, "A", "a.test:80", nil, "HEAD / HTTP/1.1\r\nHost: a.test\r\n\r\n")
	require.Equal(t, int64(10), response.ContentLength)
	authority, err := server.Authority()
	require.NoError(t, err)
	pool := x509.NewCertPool()
	require.True(t, pool.AppendCertsFromPEM(authority))
	response, body = fetch(t, server, "A", "www.a.test:443", pool, get("www.a.test", "/docs/"))
	require.Equal(t, "page", body)
	response, body = fetch(t, server, "A", "b.test:443", pool, get("b.test", "/"))
	require.Equal(t, "other", body)
	statistics := server.Statistics()
	require.Equal(t, int64(10), statistics["A"].Requests)
	require.Equal(t, int64(2), statistics["A"].Errors)
	require.Equal(t, int64(10+4*3+12+19+10+10+4), statistics["A"].Bytes)
	require.InDelta(t, time.Now().Unix(), statistics["A"].Last, 5)
	require.Equal(t, int64(2), statistics["Any"].Requests)
	server.Rename("A", "B")
	require.Equal(t, int64(10), server.Statistics()["B"].Requests)
	server.ClearStatistics("B")
	require.NotContains(t, server.Statistics(), "B")
	server.Apply([]config.Static{{ID: "A", Enabled: true}})
	require.Empty(t, server.Statistics(), "counters of a site that is gone are dropped")
	response, body = fetch(t, server, "A", "c.test:80", nil, get("c.test", "/"))
	require.Equal(t, http.StatusNotFound, response.StatusCode, "the site of the user answers")
	require.Equal(t, "404 page not found\n", body)
	server.Apply(nil)
	response, _ = fetch(t, server, "A", "a.test:80", nil, get("a.test", "/"))
	require.Equal(t, http.StatusBadGateway, response.StatusCode)
}

func TestServer_HTTPSOff(t *testing.T) {
	server := makeServer(t)
	page := store(t, server, "plain")
	server.Apply([]config.Static{{ID: "P", Enabled: true, Hosts: []string{"p.test"},
		Files: []config.StaticFile{{Path: "/", Status: 200, Hash: page}}}})
	response, body := fetch(t, server, "P", "p.test:80", nil, get("p.test", "/"))
	require.Equal(t, http.StatusOK, response.StatusCode)
	require.Equal(t, "plain", body)
	authority, err := server.Authority()
	require.NoError(t, err)
	pool := x509.NewCertPool()
	require.True(t, pool.AppendCertsFromPEM(authority))
	for _, name := range []string{"p.test", "other.test"} {
		conn, err := net.Dial("tcp", server.Address())
		require.NoError(t, err)
		conn.SetDeadline(time.Now().Add(5 * time.Second))
		credentials := base64.StdEncoding.EncodeToString([]byte("P:" + server.Secret()))
		fmt.Fprintf(conn, "CONNECT %v:443 HTTP/1.1\r\nProxy-Authorization: Basic %v\r\n\r\n",
			name, credentials)
		reader := bufio.NewReader(conn)
		response, err := http.ReadResponse(reader, nil)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, response.StatusCode)
		client := tls.Client(&readConn{Conn: conn, reader: reader}, &tls.Config{RootCAs: pool,
			ServerName: name})
		require.Error(t, client.Handshake(), "no certificate without HTTPS")
		conn.Close()
	}
	require.Eventually(t, func() bool {
		return server.Statistics()["P"].Refused == 2
	}, 5*time.Second, 10*time.Millisecond)
	server.Apply([]config.Static{{ID: "P", Enabled: true, HTTPS: true, Hosts: []string{"q.test"}}})
	_, err = server.certificate("r.test", "other")
	require.EqualError(t, err, "no site for host 'r.test'")
}

func TestServer_Refuses(t *testing.T) {
	server := makeServer(t)
	server.Apply([]config.Static{{ID: "A", Enabled: true, Hosts: []string{"a.test"},
		Files: []config.StaticFile{{Path: "/", Status: 200, Hash: strings.Repeat("c", 64)}}}})
	for _, item := range []struct {
		request string
		status  int
	}{
		{"CONNECT a.test:80 HTTP/1.1\r\nHost: a.test\r\n\r\n", http.StatusProxyAuthRequired},
		{"CONNECT a.test:80 HTTP/1.1\r\nProxy-Authorization: Basic " +
			base64.StdEncoding.EncodeToString([]byte("A:wrong")) + "\r\n\r\n",
			http.StatusProxyAuthRequired},
		{"CONNECT a.test:80 HTTP/1.1\r\nProxy-Authorization: Basic ***\r\n\r\n",
			http.StatusProxyAuthRequired},
		{"CONNECT a.test:80 HTTP/1.1\r\nProxy-Authorization: Basic " +
			base64.StdEncoding.EncodeToString([]byte("A")) + "\r\n\r\n",
			http.StatusProxyAuthRequired},
		{get("a.test", "/"), http.StatusMethodNotAllowed},
	} {
		conn, err := net.Dial("tcp", server.Address())
		require.NoError(t, err)
		_, err = io.WriteString(conn, item.request)
		require.NoError(t, err)
		response, err := http.ReadResponse(bufio.NewReader(conn), nil)
		require.NoError(t, err)
		require.Equal(t, item.status, response.StatusCode, item.request)
		conn.Close()
	}
	server.Apply([]config.Static{{ID: "A", Enabled: true, Hosts: []string{"a.test"},
		Files: []config.StaticFile{{Path: "/", Status: 200, Hash: strings.Repeat("c", 64)}}},
		{ID: "B", Enabled: true, Hosts: []string{"b.test"}}})
	response, _ := fetch(t, server, "A", "a.test:80", nil, get("c.test", "/"))
	require.Equal(t, http.StatusInternalServerError, response.StatusCode,
		"the site of the user answers, its body is missing")
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "http://c.test/", nil)
	server.serve(recorder, request.WithContext(context.WithValue(request.Context(),
		sessionKey{}, session{user: "C", target: "c.test"})))
	require.Equal(t, http.StatusNotFound, recorder.Code)
	require.Equal(t, "No site for host 'c.test'\n", recorder.Body.String())
	conn, err := net.Dial("tcp", server.Address())
	require.NoError(t, err)
	io.WriteString(conn, "garbage\r\n\r\n")
	_, err = conn.Read(make([]byte, 1))
	require.ErrorIs(t, err, io.EOF)
	conn.Close()
}

func TestServer_Store(t *testing.T) {
	server := makeServer(t)
	hash := store(t, server, "hello")
	require.Equal(t, "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824", hash)
	require.Equal(t, hash, store(t, server, "hello"))
	data, err := server.Read(hash)
	require.NoError(t, err)
	require.Equal(t, "hello", string(data))
	_, err = server.Open("../x")
	require.EqualError(t, err, "invalid content hash '../x'")
	_, err = server.Read(strings.Repeat("d", 64))
	require.ErrorIs(t, err, os.ErrNotExist)
	unused := store(t, server, "unused")
	require.Equal(t, []string{strings.Repeat("d", 64)}, server.Missing([]string{hash,
		strings.Repeat("d", 64)}))
	require.Equal(t, 0, server.Clean([]string{hash}, time.Now()))
	require.Equal(t, 1, server.Clean([]string{hash}, time.Now().Add(2*time.Hour)))
	require.Equal(t, []string{unused}, server.Missing([]string{hash, unused}))
	_, _, err = server.Store(io.LimitReader(zeros{}, MaxFileSize+1))
	require.EqualError(t, err, "file is larger than 64 MB")
	entries, err := os.ReadDir(filepath.Join(server.folder, filesFolder))
	require.NoError(t, err)
	require.Len(t, entries, 1, "no temporary files are left")
}

type zeros struct{}

func (zeros) Read(buffer []byte) (int, error) {
	clear(buffer)
	return len(buffer), nil
}

func TestAuthority_Kept(t *testing.T) {
	folder := t.TempDir()
	first := newAuthority(folder)
	pem, err := first.certificate()
	require.NoError(t, err)
	now := time.Now()
	leaf, err := first.issue("a.test", now)
	require.NoError(t, err)
	same, err := first.issue("a.test", now)
	require.NoError(t, err)
	require.Same(t, leaf, same)
	renewed, err := first.issue("a.test", now.Add(398*24*time.Hour))
	require.NoError(t, err)
	require.NotSame(t, leaf, renewed)
	address, err := first.issue("10.0.0.1", now)
	require.NoError(t, err)
	require.Equal(t, "10.0.0.1", address.Leaf.IPAddresses[0].String())
	_, err = first.issue("", now)
	require.EqualError(t, err, "server name is empty")
	second := newAuthority(folder)
	again, err := second.certificate()
	require.NoError(t, err)
	require.Equal(t, pem, again)
	require.NoError(t, os.WriteFile(filepath.Join(folder, authorityKeyName), []byte("bad"), 0o600))
	_, err = newAuthority(folder).certificate()
	require.ErrorContains(t, err, "failed to load CA")
}

func TestFindSite_Order(t *testing.T) {
	sites := []config.Static{{Hosts: []string{"*"}}, {Hosts: []string{"*.test"}},
		{Hosts: []string{"*.a.test"}}, {Hosts: []string{"a.test"}}}
	for host, expected := range map[string]string{"a.test": "a.test", "b.a.test": "*.a.test",
		"c.b.a.test": "*.a.test", "b.test": "*.test", "other": "*"} {
		site, found := FindSite(sites, host)
		require.True(t, found)
		require.Equal(t, expected, site.Hosts[0], host)
	}
	_, found := FindSite(sites[1:], "other")
	require.False(t, found)
}

func TestServer_Closed(t *testing.T) {
	folder := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(folder, "file"), nil, 0o600))
	_, err := New(filepath.Join(folder, "file"), nil)
	require.ErrorContains(t, err, "failed to create directory")
	server := makeServer(t)
	require.Equal(t, server.Address(), fmt.Sprintf("127.0.0.1:%v", server.Port()))
	require.Equal(t, server.listener.Addr(), server.conns.Addr())
	require.NoError(t, os.RemoveAll(filepath.Join(server.folder, filesFolder)))
	_, _, err = server.Store(strings.NewReader("x"))
	require.ErrorContains(t, err, "failed to create file")
	server.Close()
	local, remote := net.Pipe()
	defer remote.Close()
	server.conns.Push(local)
	_, err = local.Write([]byte("x"))
	require.ErrorIs(t, err, io.ErrClosedPipe)
	_, err = server.conns.Accept()
	require.ErrorIs(t, err, net.ErrClosed)
}
