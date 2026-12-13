package server

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"proximity/internal/config"
	"proximity/internal/link"
	"proximity/internal/router"
	"proximity/internal/tools"
)

// NOTE: A fake probe listener: it answers CONNECT, then the test plays the log line of the
// router through observe, keyed by the port of the client.
func startFakeProxy(t *testing.T, react func(target string, port int,
	connection net.Conn)) string {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { listener.Close() })
	go func() {
		for {
			connection, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer connection.Close()
				request, err := http.ReadRequest(bufio.NewReader(connection))
				if err != nil {
					return
				}
				_, _ = connection.Write([]byte("HTTP/1.1 200 Connection established\r\n\r\n"))
				react(request.RequestURI, connection.RemoteAddr().(*net.TCPAddr).Port, connection)
			}()
		}
	}()
	return listener.Addr().String()
}

func TestParseTrial_Lines(t *testing.T) {
	result := parseTrial("[TCP] 127.0.0.1:4000 --> a.test:443 match DomainSuffix(a.test) using "+
		"Fallback 1[SOCKS5 1]", time.Second)
	require.Equal(t, trialResult{rule: "DomainSuffix(a.test)", chain: []string{"Fallback 1",
		"SOCKS5 1"}, elapsed: time.Second}, result)
	result = parseTrial("[TCP] 127.0.0.1:4000(curl) --> a.test:443 doesn't match any rule using "+
		"DIRECT", time.Second)
	require.Equal(t, "Match", result.rule)
	result = parseTrial("[TCP] dial HOST 1 (match IPCIDR/10.0.0.0/8) 127.0.0.1:4000 --> "+
		"10.1.1.1:22 error: connect: connection refused", time.Second)
	require.Equal(t, "IPCIDR(10.0.0.0/8)", result.rule)
	require.Equal(t, []string{"HOST 1"}, result.chain)
	require.EqualError(t, result.err, "connect: connection refused")
	require.Equal(t, "Match", readableRule("Match/"))
	require.Equal(t, "Odd", readableRule("Odd"))
	require.Equal(t, "", parseTrial("unrelated", 0).rule)
}

func TestServer_Timing(t *testing.T) {
	server := makeServer(t)
	admin := login(t, server, "admin", "secret123")
	code, body, _ := call(t, server, admin, http.MethodPost, "/api/outbounds", config.Outbound{
		Type: config.TypeSocks5, Enabled: true, Socks5: &config.Socks5Options{Server: "127.0.0.1",
			Port: 1080}})
	require.Equal(t, http.StatusOK, code, body)
	code, body, _ = call(t, server, admin, http.MethodPost, "/api/tools/timing",
		timingRequest{URL: "ftp://a.test"})
	require.Equal(t, http.StatusBadRequest, code)
	require.Equal(t, "unexpected scheme 'ftp'", body["error"])
	code, body, _ = call(t, server, admin, http.MethodPost, "/api/tools/timing",
		timingRequest{URL: "a.test"})
	require.Equal(t, http.StatusConflict, code)
	require.Equal(t, "router is not running", body["error"])
	backend := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter,
		request *http.Request) {
		time.Sleep(30 * time.Millisecond)
		_, _ = io.WriteString(writer, "hello")
	}))
	defer backend.Close()
	mutex, open := sync.Mutex{}, map[int]router.Connection{}
	proxy := startFakeProxy(t, func(target string, port int, connection net.Conn) {
		if strings.HasPrefix(target, "gone.test") {
			return
		} else if strings.HasPrefix(target, "refused.test") {
			server.observe(fmt.Sprintf("[TCP] dial DIRECT (match Match/) 127.0.0.1:%v --> %v "+
				"error: connect: connection refused", port, target))
			return
		}
		time.Sleep(20 * time.Millisecond)
		remote, err := net.Dial("tcp", target)
		if err != nil {
			return
		}
		defer remote.Close()
		mutex.Lock()
		open[port] = router.Connection{ID: strconv.Itoa(port), Rule: "DomainSuffix",
			Payload: "localhost", Chains: []string{"SOCKS5 1", "Fallback 1"}, Start: time.Now(),
			Metadata: router.Metadata{SourcePort: strconv.Itoa(port)}}
		mutex.Unlock()
		go func() {
			_, _ = io.Copy(remote, connection)
		}()
		_, _ = io.Copy(connection, remote)
	})
	listener, err := net.Listen("unix", server.mihomo.Socket())
	require.NoError(t, err)
	controller := http.Server{Handler: http.HandlerFunc(func(writer http.ResponseWriter,
		request *http.Request) {
		mutex.Lock()
		defer mutex.Unlock()
		if request.URL.Path == "/dns/query" {
			_, _ = io.WriteString(writer, `{"Status":0,"Answer":[{"type":1,"data":"127.0.0.1"}]}`)
			return
		}
		result := router.Connections{Items: []router.Connection{}}
		for _, connection := range open {
			result.Items = append(result.Items, connection)
		}
		_ = json.NewEncoder(writer).Encode(result)
	})}
	go func() { _ = controller.Serve(listener) }()
	defer controller.Close()
	_, text, err := net.SplitHostPort(proxy)
	require.NoError(t, err)
	port, err := strconv.Atoi(text)
	require.NoError(t, err)
	require.NoError(t, server.store.Update(func(config *config.Config) error {
		config.Settings.MixedPort, config.Settings.BindAddress = port, "127.0.0.1"
		return nil
	}))
	server.mutex.Lock()
	server.running, server.probe.port = false, port
	server.mutex.Unlock()
	server.synchronize()
	ctx := context.Background()
	_, backendPort, err := net.SplitHostPort(backend.Listener.Addr().String())
	require.NoError(t, err)
	request := timingRequest{URL: "http://localhost:" + backendPort, Count: 2}
	address, err := request.normalize()
	require.NoError(t, err)
	result := server.measure(ctx, address, request.Count)
	require.Equal(t, "http://localhost:"+backendPort+"/", result.URL)
	require.Equal(t, []string{"127.0.0.1"}, result.Addresses)
	require.Positive(t, result.DNS)
	require.Equal(t, "DomainSuffix(localhost)", result.Route.Rule)
	require.Equal(t, []string{"Fallback 1", "SOCKS5 1"}, result.Route.Chain)
	require.Equal(t, "Fallback 1", result.Route.Target)
	require.Len(t, result.Route.Runs, 2)
	require.Len(t, result.Outbounds, 2)
	for _, runs := range [][]stageTiming{result.Route.Runs, result.Outbounds[0].Runs,
		result.Outbounds[1].Runs} {
		for _, run := range runs {
			require.Empty(t, run.Error)
			require.True(t, run.Dialed)
			require.GreaterOrEqual(t, run.Connect, 15.0)
			require.GreaterOrEqual(t, run.Wait, 25.0)
			require.Zero(t, run.TLS)
			require.Equal(t, http.StatusOK, run.Status)
			require.Equal(t, int64(5), run.Size)
			require.InDelta(t, run.Total, run.Connect+run.Wait+run.Transfer, 0.01)
		}
	}
	{
		address, err := url.Parse("http://gone.test/")
		require.NoError(t, err)
		run, connection := server.timeRun(ctx, proxy, "", address)
		require.Contains(t, run.Error, "failed to read answer of 'gone.test'")
		require.Empty(t, connection.ID)
		address, err = url.Parse("http://refused.test/")
		require.NoError(t, err)
		run, _ = server.timeRun(ctx, proxy, "", address)
		require.Equal(t, "connect: connection refused", run.Error)
		run, _ = server.timeRun(ctx, "127.0.0.1:1", "", address)
		require.Contains(t, run.Error, "failed to connect to router '127.0.0.1:1'")
		result := server.timeOutbound(ctx, config.Outbound{ID: "Gone"}, nil, address, 1)
		require.Equal(t, "outbound 'Gone' is not active in the router", result.Error)
		require.Empty(t, result.Runs)
	}
}

func TestServer_Tools(t *testing.T) {
	server := makeServer(t)
	admin := login(t, server, "admin", "secret123")
	code, body, _ := call(t, server, admin, http.MethodPost, "/api/users",
		userRequest{Name: "viewer", Password: "viewer123", Confirm: "viewer123",
			Role: config.RoleUser})
	require.Equal(t, http.StatusOK, code, body)
	viewer := login(t, server, "viewer", "viewer123")
	for _, path := range []string{"/api/tools/lookup", "/api/tools/ping"} {
		code, _, _ = call(t, server, viewer, http.MethodPost, path, toolRequest{Host: "a.test"})
		require.Equal(t, http.StatusForbidden, code)
		code, body, _ = call(t, server, admin, http.MethodPost, path, toolRequest{Host: ""})
		require.Equal(t, http.StatusBadRequest, code)
		require.Equal(t, "host does not exist", body["error"])
		code, body, _ = call(t, server, admin, http.MethodPost, path, toolRequest{Host: "a.test"})
		require.Equal(t, http.StatusConflict, code)
		require.Equal(t, "router is not running", body["error"])
		code, _, _ = call(t, server, admin, http.MethodPost, path, "bad")
		require.Equal(t, http.StatusBadRequest, code)
	}
	require.NotZero(t, server.probe.port)
	require.Len(t, server.probe.secret, 32)
	require.Equal(t, "127.0.0.1:7899", server.mixedAddress(config.Settings{MixedPort: 7899,
		BindAddress: "*"}))
	require.Equal(t, "10.0.0.2:7899", server.mixedAddress(config.Settings{MixedPort: 7899,
		BindAddress: "10.0.0.2"}))
	_, err := server.probeUser("missing")
	require.EqualError(t, err, "outbound 'missing' is not active in the router")
}

func TestServer_Trial(t *testing.T) {
	server := makeServer(t)
	good := "[TCP] 127.0.0.1:%v --> %v match DomainSuffix(good.test) using Fallback 1[SOCKS5 1]"
	bad := "[TCP] dial HOST 1 (match Match/) 127.0.0.1:%v --> %v error: connect: refused"
	keys := httptest.NewUnstartedServer(nil)
	keys.StartTLS()
	certificate := keys.TLS.Certificates[0]
	keys.Close()
	proxy := startFakeProxy(t, func(target string, port int, connection net.Conn) {
		switch target {
		case "good.test:80", "kept.test:22":
			server.observe(fmt.Sprintf(good, port, target))
			_, _ = io.Copy(io.Discard, connection)
		case "closing.test:22":
			server.observe(fmt.Sprintf(good, port, target))
			time.Sleep(100 * time.Millisecond)
		case "web.test:80", "mute.test:80":
			server.observe(fmt.Sprintf(good, port, target))
			if request, err := http.ReadRequest(bufio.NewReader(connection)); err == nil &&
				request.Method == http.MethodHead && target == "web.test:80" {
				_, _ = connection.Write([]byte("HTTP/1.1 204 No Content\r\n\r\n"))
			}
		case "secure.test:443", "alert.test:443":
			server.observe(fmt.Sprintf(good, port, target))
			settings := &tls.Config{}
			if target == "secure.test:443" {
				settings.Certificates = []tls.Certificate{certificate}
			}
			_ = tls.Server(connection, settings).Handshake()
		case "bad.test:80":
			server.observe(fmt.Sprintf(bad, port, target))
		case "slow.test:80":
			_, _ = io.Copy(io.Discard, connection)
		}
	})
	none := func([]string) time.Duration { return 0 }
	settle := func([]string) time.Duration { return 400 * time.Millisecond }
	ctx := context.Background()
	result := server.trial(ctx, proxy, "probe1", "good.test:80", none)
	require.NoError(t, result.err)
	require.Equal(t, "DomainSuffix(good.test)", result.rule)
	require.Equal(t, []string{"Fallback 1", "SOCKS5 1"}, result.chain)
	require.Positive(t, result.elapsed)
	result = server.trial(ctx, proxy, "", "bad.test:80", none)
	require.EqualError(t, result.err, "connect: refused")
	require.Equal(t, "Match", result.rule)
	result = server.trial(ctx, proxy, "", "silent.test:80", none)
	require.EqualError(t, result.err, "connection closed by the router")
	result = server.trial(ctx, proxy, "", "closing.test:22", settle)
	require.EqualError(t, result.err, "closed by the far side: the proxy could not reach the target")
	require.True(t, result.proxied)
	result = server.trial(ctx, proxy, "", "kept.test:22", settle)
	require.NoError(t, result.err)
	require.True(t, result.proxied)
	for _, target := range []string{"web.test:80", "secure.test:443", "alert.test:443"} {
		result = server.trial(ctx, proxy, "", target, settle)
		require.NoError(t, result.err, target)
		require.False(t, result.proxied, target)
		require.Positive(t, result.elapsed, target)
	}
	{
		result = server.trial(ctx, proxy, "", "mute.test:80", settle)
		require.ErrorContains(t, result.err, "target did not answer through the proxy: "+
			"failed to read answer of 'mute.test:80'")
		require.False(t, result.proxied)
	}
	{
		ctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
		defer cancel()
		result = server.trial(ctx, proxy, "", "slow.test:80", none)
		require.EqualError(t, result.err, "router did not report the connection")
		result = server.trial(ctx, "127.0.0.1:1", "", "slow.test:80", none)
		require.ErrorContains(t, result.err, "failed to connect to router '127.0.0.1:1'")
	}
	require.Empty(t, server.probe.waiters)
	snapshot := config.Default()
	snapshot.Outbounds = []config.Outbound{{ID: "SOCKS5 1", Type: config.TypeSocks5},
		{ID: "HOST 1", Type: config.TypeHost}}
	settleFor := server.settleFor(snapshot, time.Second)
	require.Equal(t, time.Second, settleFor([]string{"Fallback 1", "SOCKS5 1"}))
	require.Zero(t, settleFor([]string{"HOST 1"}))
	require.Zero(t, settleFor(nil))
	require.Equal(t, time.Second, settleProxy(snapshot.Outbounds[0], time.Second)(nil))
	require.Zero(t, settleProxy(snapshot.Outbounds[1], time.Second)(nil))
}

func TestServer_Inspect(t *testing.T) {
	server := makeServer(t)
	// NOTE: The real resolver of a host captured by Proximity answers with fake-IP.
	server.lookupSystem = func(_ context.Context, host string) ([]string, error) {
		return nil, fmt.Errorf("lookup %v: no such host", host)
	}
	admin := login(t, server, "admin", "secret123")
	code, body, _ := call(t, server, admin, http.MethodPost, "/api/outbounds", config.Outbound{
		Type: config.TypeSocks5, Enabled: true, Socks5: &config.Socks5Options{Server: "127.0.0.1",
			Port: 1080}, DNS: config.DNSOptions{Servers: []string{"tcp://192.0.2.53"}}})
	require.Equal(t, http.StatusOK, code, body)
	code, body, _ = call(t, server, admin, http.MethodPost, "/api/routes", config.Route{
		Directive: "DOMAIN-SUFFIX", Target: "SOCKS5 1", Enabled: true, Params: []string{"good.test"}})
	require.Equal(t, http.StatusOK, code, body)
	good := "[TCP] 127.0.0.1:%v --> %v match DomainSuffix(good.test) using SOCKS5 1"
	proxy := startFakeProxy(t, func(target string, port int, connection net.Conn) {
		switch target {
		case "good.test:80":
			server.observe(fmt.Sprintf(good, port, target))
			if _, err := http.ReadRequest(bufio.NewReader(connection)); err == nil {
				_, _ = connection.Write([]byte("HTTP/1.1 200 OK\r\nContent-Length: 0\r\n\r\n"))
			}
			_, _ = io.Copy(io.Discard, connection)
		case "192.0.2.53:53":
			for {
				size := make([]byte, 2)
				if _, err := io.ReadFull(connection, size); err != nil {
					return
				}
				query := make([]byte, binary.BigEndian.Uint16(size))
				if _, err := io.ReadFull(connection, query); err != nil {
					return
				}
				answer := append([]byte{}, query...)
				answer[2], answer[3] = 0x81, 0x80
				if query[len(query)-3] == tools.TypeA {
					answer[7] = 1
					answer = append(answer, 0xc0, 12, 0, 1, 0, 1, 0, 0, 0, 60, 0, 4, 192, 0, 2, 7)
				}
				_, _ = connection.Write(append(binary.BigEndian.AppendUint16(nil,
					uint16(len(answer))), answer...))
			}
		}
	})
	_, text, err := net.SplitHostPort(proxy)
	require.NoError(t, err)
	port, err := strconv.Atoi(text)
	require.NoError(t, err)
	require.NoError(t, server.store.Update(func(config *config.Config) error {
		config.Settings.MixedPort, config.Settings.BindAddress = port, "127.0.0.1"
		return nil
	}))
	server.mutex.Lock()
	server.running, server.probe.port = false, port
	server.mutex.Unlock()
	server.synchronize()
	require.Equal(t, proxy, server.probeAddress())
	ctx := context.Background()
	result := server.inspect(ctx, toolRequest{Host: "good.test", Port: 80})
	require.Equal(t, "DomainSuffix(good.test)", result.Route.Rule)
	require.Equal(t, "SOCKS5 1", result.Route.Target)
	require.False(t, result.Route.Proxied)
	require.Empty(t, result.Route.Error)
	require.NotEmpty(t, result.Problem)
	require.Len(t, result.Outbounds, 2)
	direct, socks := result.Outbounds[0], result.Outbounds[1]
	require.Equal(t, config.TargetDirect, direct.ID)
	require.Equal(t, link.StateUp, direct.State)
	require.Equal(t, "system", direct.Resolvers[0].Server)
	require.NotEmpty(t, direct.Resolvers[0].Error)
	require.Empty(t, direct.Connect.Error)
	require.False(t, direct.Connect.Proxied)
	require.Equal(t, []resolverCheck{{Server: "tcp://192.0.2.53#SOCKS5 1",
		Addresses: []string{"192.0.2.7"}, Latency: socks.Resolvers[0].Latency}}, socks.Resolvers)
	require.False(t, socks.Connect.Proxied)
	require.Empty(t, socks.Connect.Error)
	{
		result := server.inspect(ctx, toolRequest{Host: "127.0.0.1", Port: 80})
		require.Equal(t, []string{"127.0.0.1"}, result.Addresses)
		require.Empty(t, result.Outbounds[0].Resolvers)
		require.Equal(t, "connection closed by the router", result.Route.Error)
		require.Equal(t, "connection closed by the router", result.Outbounds[1].Connect.Error)
	}
	{
		require.Equal(t, map[string]int{config.TargetDirect: probeSourceBase,
			"SOCKS5 1": probeSourceBase + router.ProbeSourceSize}, server.layout.Sources)
		require.Equal(t, "outbound 'Gone' is not active in the router",
			server.resolveVia(ctx, "tcp://192.0.2.53#Gone", "a.test").Error)
		require.Equal(t, "outbound 'Gone' is not active in the router",
			server.checkQUIC(ctx, "Gone", "a.test:443").Error)
		short, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
		defer cancel()
		require.Contains(t, server.checkQUIC(short, "SOCKS5 1", "a.test:443").Error,
			"failed to associate UDP with '"+proxy+"'")
		require.Nil(t, result.Outbounds[1].QUIC)
		require.Contains(t, server.resolveVia(ctx, "bad://x", "a.test").Error, "unexpected scheme")
	}
	tool := filepath.Join(t.TempDir(), "ping")
	require.NoError(t, os.WriteFile(tool, []byte("#!/bin/bash\nprintf '%s\\n' \"$*\" > \"$0.args\"\n"+
		"echo '64 bytes from 127.0.0.1: icmp_seq=1 ttl=64 time=0.05 ms'\n"+
		"echo '64 bytes from 127.0.0.1: icmp_seq=2 ttl=64 time=0.07 ms'\n"), 0o700))
	server.options.Tools.Ping = tool
	pinged := server.pingAll(ctx, toolRequest{Host: "127.0.0.1", Port: 80, Count: 2},
		netip.MustParseAddr("127.0.0.1"))
	require.Equal(t, "127.0.0.1", pinged.Address)
	require.False(t, pinged.Fake)
	require.Equal(t, config.TargetDirect, pinged.System)
	require.Equal(t, methodICMP, pinged.Outbounds[0].Method)
	require.Len(t, pinged.Outbounds[0].Replies, 2)
	arguments, err := os.ReadFile(tool + ".args")
	require.NoError(t, err)
	require.Equal(t, "-n -c 2 -i 0.2 -W 1 127.0.0.1\n", string(arguments))
	require.Equal(t, methodTCP, pinged.Outbounds[1].Method)
	require.Empty(t, pinged.Outbounds[1].Replies)
	require.Equal(t, "connection closed by the router", pinged.Outbounds[1].Error)
	{
		require.NoError(t, os.WriteFile(tool, []byte("#!/bin/bash\necho 'ping: unreachable'\n"+
			"exit 1\n"), 0o700))
		pinged := server.pingAll(ctx, toolRequest{Host: "127.0.0.1", Port: 80, Count: 1},
			netip.MustParseAddr("127.0.0.1"))
		require.Equal(t, "ping: unreachable", pinged.Outbounds[0].Error)
		pinged = server.pingAll(ctx, toolRequest{Host: "name.test", Port: 80, Count: 1},
			netip.MustParseAddr("127.0.0.1"))
		require.False(t, pinged.Fake)
		server.options.HostNetwork = true
		pinged = server.pingAll(ctx, toolRequest{Host: "name.test", Port: 80, Count: 1},
			netip.MustParseAddr("127.0.0.1"))
		require.True(t, pinged.Capture)
		require.True(t, pinged.Fake)
		pinged = server.pingAll(ctx, toolRequest{Host: "127.0.0.1", Port: 80, Count: 1},
			netip.MustParseAddr("127.0.0.1"))
		require.False(t, pinged.Fake)
	}
}

func TestSplitStages_Marks(t *testing.T) {
	marks := tools.Marks{Handshake: 30 * time.Millisecond, FirstByte: 50 * time.Millisecond,
		Done: 60 * time.Millisecond, Status: 200, Size: 5}
	require.Equal(t, stageTiming{Connect: 20, Dialed: true, TLS: 10, Wait: 20, Transfer: 10,
		Total: 60, Status: 200, Size: 5}, splitStages(marks, 20*time.Millisecond))
	require.Equal(t, stageTiming{TLS: 30, Wait: 20, Transfer: 10, Total: 60, Status: 200,
		Size: 5}, splitStages(marks, 0))
	marks.Handshake = 0
	require.Equal(t, stageTiming{Connect: 20, Dialed: true, Wait: 30, Transfer: 10, Total: 60,
		Status: 200, Size: 5}, splitStages(marks, 20*time.Millisecond))
	require.Equal(t, 50.0, splitStages(marks, time.Second).Connect)
	marks.Untrusted = "the issuer 'Test Root' of the certificate is not known"
	require.Equal(t, marks.Untrusted, splitStages(marks, 0).Untrusted)
}

func TestSystemPing_Rules(t *testing.T) {
	snapshot := config.Default()
	snapshot.Outbounds = []config.Outbound{{ID: "Tunnel", Type: config.TypeAmneziaWG, Slot: 4,
		Enabled: true, AmneziaWG: &config.AmneziaWGOptions{Config: sampleTunnel}},
		{ID: "Proxy", Type: config.TypeSocks5, Slot: 5, Enabled: true,
			Socks5: &config.Socks5Options{Server: "10.0.0.1", Port: 1080}}}
	snapshot.Routes = []config.Route{
		{Key: "a", Directive: "IP-CIDR", Target: "Tunnel", Enabled: true, Params: []string{"10.8.0.0/16"}},
		{Key: "b", Directive: "IP-CIDR", Target: "Proxy", Enabled: true, Params: []string{"10.9.0.0/16"}}}
	links := map[string]link.Status{"Tunnel": {State: link.StateUp}, "Proxy": {State: link.StateUp}}
	via, blocked := systemPing(snapshot, links, netip.MustParseAddr("10.8.1.1"), nil)
	require.Equal(t, "Tunnel", via)
	require.False(t, blocked)
	via, blocked = systemPing(snapshot, links, netip.MustParseAddr("10.9.1.1"), nil)
	require.Equal(t, "", via)
	require.True(t, blocked)
	via, _ = systemPing(snapshot, links, netip.MustParseAddr("192.0.2.1"), nil)
	require.Equal(t, config.TargetDirect, via)
	snapshot.Routes = append(snapshot.Routes, config.Route{Key: "c", Directive: "GEOIP",
		Target: "Tunnel", Enabled: true, Params: []string{"RU"}})
	networksFunc := func(_ string) ([]netip.Prefix, error) {
		return []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")}, nil
	}
	via, blocked = systemPing(snapshot, links, netip.MustParseAddr("192.0.2.1"), networksFunc)
	require.Equal(t, "Tunnel", via)
	require.False(t, blocked)
	via, blocked = systemPing(snapshot, links, netip.MustParseAddr("198.51.100.1"), networksFunc)
	require.Equal(t, config.TargetDirect, via)
	require.False(t, blocked)
	require.Equal(t, "last line", lastOutputLine("first\n\nlast line\n"))
	require.Equal(t, "", lastOutputLine("\n"))
	require.Equal(t, []string{"A", "B"}, parseChain("A[B]"))
}

func TestTimingRequest_Normalize(t *testing.T) {
	request := timingRequest{URL: " Example.com#top "}
	address, err := request.normalize()
	require.NoError(t, err)
	require.Equal(t, "https://Example.com/", address.String())
	require.Equal(t, defaultTimingCount, request.Count)
	request = timingRequest{URL: "HTTP://user:secret@a.test:8080/path?q=1", Count: 50}
	address, err = request.normalize()
	require.NoError(t, err)
	require.Equal(t, "http://a.test:8080/path?q=1", address.String())
	require.Equal(t, maxTimingCount, request.Count)
	for text, problem := range map[string]string{"": "host does not exist",
		"ftp://a.test": "unexpected scheme 'ftp'", "http://a b": "cannot parse"} {
		request = timingRequest{URL: text}
		_, err = request.normalize()
		require.ErrorContains(t, err, problem)
	}
}

func TestToolRequest_Normalize(t *testing.T) {
	for text, expected := range map[string]toolRequest{
		"a.test":                       {Host: "a.test", Port: 443, Count: 5},
		"a.test:22":                    {Host: "a.test", Port: 22, Count: 5},
		"http://a.test/path":           {Host: "a.test", Port: 80, Count: 5},
		"https://[2001:db8::1]:8443/x": {Host: "2001:db8::1", Port: 8443, Count: 5},
		" 10.0.0.1 ":                   {Host: "10.0.0.1", Port: 443, Count: 5}} {
		request := toolRequest{Host: text}
		require.NoError(t, request.normalize(), text)
		require.Equal(t, expected, request, text)
	}
	request := toolRequest{Host: "a.test", Port: 25, Count: 99}
	require.NoError(t, request.normalize())
	require.Equal(t, toolRequest{Host: "a.test", Port: 25, Count: maxPingCount}, request)
	for _, text := range []string{"", "a b", "user@a.test", "http://%zz"} {
		request := toolRequest{Host: text}
		require.Error(t, request.normalize(), text)
	}
	request = toolRequest{Host: "a.test", Port: 70000}
	require.EqualError(t, request.normalize(), "invalid port (70000)")
}
