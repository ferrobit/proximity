package tools

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"golang.org/x/net/quic"

	"proximity/internal/config"
)

type issuedCertificate struct {
	certificate *x509.Certificate
	key         *ecdsa.PrivateKey
}

func makeAnswer(t *testing.T, query []byte, code byte, records ...[]byte) []byte {
	result := append([]byte{}, query...)
	result[2], result[3] = 0x81, 0x80|code
	binary.BigEndian.PutUint16(result[6:], uint16(len(records)))
	for _, record := range records {
		kind := uint16(TypeA)
		if len(record) == 16 {
			kind = TypeAAAA
		}
		result = append(result, 0xc0, 12)
		result = binary.BigEndian.AppendUint16(result, kind)
		result = append(result, 0, 1, 0, 0, 0, 60)
		result = binary.BigEndian.AppendUint16(result, uint16(len(record)))
		result = append(result, record...)
	}
	return result
}

func answerFor(t *testing.T, query []byte) []byte {
	kind := binary.BigEndian.Uint16(query[len(query)-4:])
	if strings.Contains(string(query), "missing") {
		return makeAnswer(t, query, 3)
	} else if kind == TypeAAAA {
		return makeAnswer(t, query, 0, net.ParseIP("2001:db8::1").To16())
	}
	return makeAnswer(t, query, 0, []byte{192, 0, 2, 1}, []byte{192, 0, 2, 2})
}

func serveStream(t *testing.T, connection net.Conn) {
	defer connection.Close()
	for {
		size := make([]byte, 2)
		if _, err := io.ReadFull(connection, size); err != nil {
			return
		}
		query := make([]byte, binary.BigEndian.Uint16(size))
		if _, err := io.ReadFull(connection, query); err != nil {
			return
		}
		answer := answerFor(t, query)
		_, _ = connection.Write(append(binary.BigEndian.AppendUint16(nil, uint16(len(answer))),
			answer...))
	}
}

func startStream(t *testing.T, secure bool) string {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	if secure {
		server := httptest.NewUnstartedServer(nil)
		server.StartTLS()
		certificate := server.TLS.Certificates[0]
		rootCAs = server.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs
		server.Close()
		listener = tls.NewListener(listener, &tls.Config{Certificates: []tls.Certificate{certificate}})
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		for {
			connection, err := listener.Accept()
			if err != nil {
				return
			}
			go serveStream(t, connection)
		}
	}()
	return listener.Addr().String()
}

func startDatagram(t *testing.T) string {
	connection, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)
	t.Cleanup(func() { connection.Close() })
	go func() {
		buffer, lost := make([]byte, maxMessage), map[string]bool{}
		for {
			count, peer, err := connection.ReadFromUDP(buffer)
			if err != nil {
				return
			}
			query := slices.Clone(buffer[:count])
			if strings.Contains(string(query), "silent") {
				continue
			} else if strings.Contains(string(query), "lost") && !lost[peer.String()] {
				lost[peer.String()] = true
				continue
			}
			answer := answerFor(t, query)
			stale := slices.Clone(answer)
			stale[1]++
			_, _ = connection.WriteToUDP(stale, peer)
			_, _ = connection.WriteToUDP(answer, peer)
		}
	}()
	return connection.LocalAddr().String()
}

func startQUIC(t *testing.T) string {
	server := httptest.NewUnstartedServer(nil)
	server.StartTLS()
	certificate := server.TLS.Certificates[0]
	rootCAs = server.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs
	server.Close()
	endpoint, err := quic.Listen("udp", "127.0.0.1:0", &quic.Config{TLSConfig: &tls.Config{
		Certificates: []tls.Certificate{certificate}, NextProtos: []string{"doq", "h3"},
		MinVersion: tls.VersionTLS13}})
	require.NoError(t, err)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = endpoint.Close(ctx)
	})
	go func() {
		for {
			connection, err := endpoint.Accept(context.Background())
			if err != nil {
				return
			}
			go serveQUIC(t, connection)
		}
	}()
	return endpoint.LocalAddr().String()
}

func serveQUIC(t *testing.T, connection *quic.Conn) {
	for {
		stream, err := connection.AcceptStream(context.Background())
		if err != nil {
			return
		}
		size := make([]byte, 2)
		if _, err = io.ReadFull(stream, size); err == nil {
			query := make([]byte, binary.BigEndian.Uint16(size))
			if _, err = io.ReadFull(stream, query); err == nil {
				answer := answerFor(t, query)
				_, _ = stream.Write(append(binary.BigEndian.AppendUint16(nil,
					uint16(len(answer))), answer...))
			}
		}
		stream.Close()
	}
}

func startSocks(t *testing.T) (string, chan int) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { listener.Close() })
	sources := make(chan int, 16)
	go func() {
		for {
			control, err := listener.Accept()
			if err != nil {
				return
			}
			go serveSocks(control, sources)
		}
	}()
	return listener.Addr().String(), sources
}

func serveSocks(control net.Conn, sources chan int) {
	defer control.Close()
	reader := bufio.NewReader(control)
	greeting := make([]byte, 3)
	if _, err := io.ReadFull(reader, greeting); err != nil {
		return
	}
	_, _ = control.Write([]byte{5, greeting[2]})
	user := ""
	if greeting[2] == socksPassword {
		header := make([]byte, 2)
		if _, err := io.ReadFull(reader, header); err != nil {
			return
		}
		name := make([]byte, header[1]+1)
		if _, err := io.ReadFull(reader, name); err != nil {
			return
		}
		password := make([]byte, name[len(name)-1])
		if _, err := io.ReadFull(reader, password); err != nil {
			return
		} else if user = string(name[:len(name)-1]); string(password) != "secret" {
			_, _ = control.Write([]byte{1, 1})
			return
		}
		_, _ = control.Write([]byte{1, 0})
	}
	request := make([]byte, 10)
	if _, err := io.ReadFull(reader, request); err != nil {
		return
	} else if code := map[string]byte{"deny": 2, "odd": 9}[user]; code != 0 {
		_, _ = control.Write([]byte{5, code, 0, 1, 0, 0, 0, 0, 0, 0})
		return
	} else if user == "name" {
		_, _ = control.Write([]byte{5, 0, 0, 3, 0, 0, 0, 0, 0, 0})
		return
	}
	relay, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		return
	}
	defer relay.Close()
	upstream, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		return
	}
	defer upstream.Close()
	_, _ = control.Write(binary.BigEndian.AppendUint16([]byte{5, 0, 0, 1, 0, 0, 0, 0},
		uint16(relay.LocalAddr().(*net.UDPAddr).Port)))
	go func() {
		_, _ = io.Copy(io.Discard, reader)
		relay.Close()
		upstream.Close()
	}()
	buffer := make([]byte, maxMessage)
	count, client, err := relay.ReadFromUDP(buffer)
	if err != nil {
		return
	}
	sources <- client.Port
	_, _ = relay.WriteToUDP([]byte{1}, client)
	go func() {
		answer := make([]byte, maxMessage)
		for {
			count, peer, err := upstream.ReadFromUDP(answer)
			if err != nil {
				return
			}
			header := binary.BigEndian.AppendUint16(append([]byte{0, 0, 0, 1},
				peer.IP.To4()...), uint16(peer.Port))
			_, _ = relay.WriteToUDP(append(header, answer[:count]...), client)
		}
	}()
	for {
		target := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)}
		offset := 4 + 4
		if buffer[3] == 3 {
			offset = 4 + 1 + int(buffer[4])
		} else if buffer[3] == 4 {
			offset = 4 + 16
		}
		target.Port = int(binary.BigEndian.Uint16(buffer[offset:]))
		_, _ = upstream.WriteToUDP(buffer[offset+2:count], target)
		if count, _, err = relay.ReadFromUDP(buffer); err != nil {
			return
		}
	}
}

func plainDial(ctx context.Context, target string) (net.Conn, error) {
	dialer := net.Dialer{}
	return dialer.DialContext(ctx, "tcp", target)
}

func makeServer(t *testing.T, text string) config.DNSServer {
	result, err := config.ParseDNSServer(text)
	require.NoError(t, err)
	return result
}

func issueCertificate(t *testing.T, subject pkix.Name, expires time.Time,
	issuer *issuedCertificate) *issuedCertificate {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	template := &x509.Certificate{SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject: subject, NotBefore: time.Now().Add(-time.Hour), NotAfter: expires,
		DNSNames: []string{"a.test"}, IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature}
	parent, signer := template, key
	if issuer != nil {
		parent, signer = issuer.certificate, issuer.key
	}
	data, err := x509.CreateCertificate(rand.Reader, template, parent, &key.PublicKey, signer)
	require.NoError(t, err)
	certificate, err := x509.ParseCertificate(data)
	require.NoError(t, err)
	return &issuedCertificate{certificate: certificate, key: key}
}

func TestAnswer_Requests(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	require.True(t, Answers("a.test:80"))
	require.True(t, Answers("[2001:db8::1]:443"))
	require.False(t, Answers("a.test:22"))
	require.False(t, Answers("a.test"))
	{
		client, server := net.Pipe()
		defer client.Close()
		go func() {
			reader := bufio.NewReader(server)
			if request, err := http.ReadRequest(reader); err == nil && request.Host == "a.test" {
				_, _ = server.Write([]byte("HTTP/1.1 301 Moved\r\nContent-Length: 0\r\n\r\n"))
			}
			server.Close()
		}()
		require.NoError(t, Answer(ctx, client, bufio.NewReader(client), "a.test:80"))
	}
	{
		client, server := net.Pipe()
		defer client.Close()
		go func() {
			_, _ = bufio.NewReader(server).ReadString('\n')
			server.Close()
		}()
		require.ErrorContains(t, Answer(ctx, client, bufio.NewReader(client), "a.test:80"),
			"failed to read answer of 'a.test:80'")
		require.ErrorContains(t, Answer(ctx, client, bufio.NewReader(client), "a.test:80"),
			"failed to send request to 'a.test:80'")
	}
	{
		client, server := net.Pipe()
		defer client.Close()
		go func() {
			_, _ = io.Copy(io.Discard, server)
		}()
		go func() {
			_, _ = server.Write([]byte("SSH-2.0-OpenSSH\r\n"))
		}()
		require.ErrorContains(t, Answer(ctx, client, bufio.NewReader(client), "a.test:443"),
			"failed to start TLS with 'a.test:443'")
	}
	{
		client, _ := net.Pipe()
		require.EqualError(t, Answer(ctx, client, bufio.NewReader(client), "a.test:22"),
			"no request for port '22'")
		require.ErrorContains(t, Answer(ctx, client, bufio.NewReader(client), "a.test"),
			`cannot parse "a.test" as target`)
	}
}

func TestAsk_Answers(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	transport := DirectTransport()
	require.NoError(t, Ask(ctx, transport.Packet, startDatagram(t)))
	{
		closed, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
		require.NoError(t, err)
		target := closed.LocalAddr().String()
		require.NoError(t, closed.Close())
		err = Ask(ctx, transport.Packet, target)
		require.ErrorContains(t, err, "failed to ask DNS server '"+target+"'")
	}
	{
		err := Ask(ctx, transport.Packet, "bad")
		require.ErrorContains(t, err, "failed to connect to DNS server 'bad'")
	}
}

func TestAssociate_Relay(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	proxy, sources := startSocks(t)
	datagram, secure := startDatagram(t), startQUIC(t)
	defer func() { rootCAs = nil }()
	busy, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)
	defer busy.Close()
	first := busy.LocalAddr().(*net.UDPAddr).Port
	transport := ProxyTransport(proxy, "probe", "secret", []int{first, first + 1})
	addresses, err := Lookup(ctx, transport, makeServer(t, datagram), "a.test")
	require.NoError(t, err)
	require.Equal(t, []string{"192.0.2.1", "192.0.2.2", "2001:db8::1"}, addresses)
	require.Equal(t, first+1, <-sources)
	{
		_, port, err := net.SplitHostPort(secure)
		require.NoError(t, err)
		anonymous := ProxyTransport(proxy, "", "", nil)
		addresses, err := Lookup(ctx, anonymous, makeServer(t, "quic://example.com:"+port),
			"a.test")
		require.NoError(t, err)
		require.Len(t, addresses, 3)
		require.NotZero(t, <-sources)
		require.NoError(t, Handshake(ctx, anonymous.Packet, "example.com:"+port))
		require.NoError(t, Handshake(ctx, transport.Packet, "[::ffff:127.0.0.1]:"+port))
	}
	{
		_, err := Associate(ctx, proxy, "bob", "wrong", nil, datagram)
		require.EqualError(t, err, "failed to associate UDP with '"+proxy+
			"': invalid user name or password")
		_, err = Associate(ctx, proxy, "deny", "secret", nil, datagram)
		require.ErrorContains(t, err, "connection not allowed")
		_, err = Associate(ctx, proxy, "odd", "secret", nil, datagram)
		require.ErrorContains(t, err, "unexpected reply (9)")
		_, err = Associate(ctx, proxy, "name", "secret", nil, datagram)
		require.ErrorContains(t, err, "unexpected relay address type (3)")
		_, err = Associate(ctx, "127.0.0.1:1", "", "", nil, datagram)
		require.ErrorContains(t, err, "failed to connect to probe listener '127.0.0.1:1'")
		_, err = Associate(ctx, proxy, "", "", nil, "no-port")
		require.ErrorContains(t, err, `cannot parse "no-port" as target`)
		err = Handshake(ctx, ProxyTransport("127.0.0.1:1", "", "", nil).Packet, secure)
		require.ErrorContains(t, err, "failed to connect to probe listener")
		require.ErrorContains(t, Handshake(ctx, transport.Packet, "no-port"),
			`cannot parse "no-port" as target`)
	}
	{
		header, err := socksHeader("[2001:db8::1]:53")
		require.NoError(t, err)
		require.Equal(t, append(append([]byte{0, 0, 0, 4}, net.ParseIP("2001:db8::1")...), 0, 53),
			header)
		header, err = socksHeader("a.test:53")
		require.NoError(t, err)
		require.Equal(t, []byte{0, 0, 0, 3, 6, 'a', '.', 't', 'e', 's', 't', 0, 53}, header)
		_, err = socksHeader("a.test:port")
		require.ErrorContains(t, err, `cannot parse "port" as port`)
		_, err = socksHeader(":53")
		require.EqualError(t, err, "invalid host ''")
		require.Equal(t, 8, socksSkip([]byte{0, 0, 0, 3, 1, 'a', 0, 53, 9}))
		require.Zero(t, socksSkip([]byte{0, 0, 0, 9, 1, 2, 3}))
		require.Zero(t, socksSkip([]byte{0, 0, 1, 1, 1, 2, 3, 4, 0, 53}))
		require.Zero(t, socksSkip([]byte{0, 0, 0, 1, 1}))
	}
}

func TestCheckChain_Reasons(t *testing.T) {
	expires := time.Now().Add(time.Hour)
	root := issueCertificate(t, pkix.Name{CommonName: "Test Root"}, expires, nil)
	middle := issueCertificate(t, pkix.Name{CommonName: "Test Middle"}, expires, root)
	leaf := issueCertificate(t, pkix.Name{CommonName: "a.test"}, expires, middle)
	check := func(host string, chain ...*issuedCertificate) string {
		state := tls.ConnectionState{}
		for _, item := range chain {
			state.PeerCertificates = append(state.PeerCertificates, item.certificate)
		}
		return checkChain(state, host)
	}
	rootCAs = x509.NewCertPool()
	defer func() { rootCAs = nil }()
	{
		require.Empty(t, check("a.test"))
		require.Equal(t, "the issuer 'Test Middle' of the certificate is not known",
			check("a.test", leaf))
		require.Equal(t, "the issuer 'Test Root' of the certificate is not known",
			check("a.test", leaf, middle))
		require.Equal(t, "the issuer 'Test Root' of the certificate is not known",
			check("a.test", leaf, middle, root))
	}
	{
		rootCAs.AddCert(root.certificate)
		require.Empty(t, check("a.test", leaf, middle))
		require.Empty(t, check("a.test", leaf, middle, root))
		require.Equal(t, "the issuer 'Test Middle' of the certificate is not known",
			check("a.test", leaf))
		require.Equal(t, "certificate is valid for a.test, not b.test",
			check("b.test", leaf, middle))
	}
	{
		old := issueCertificate(t, pkix.Name{CommonName: "a.test"},
			time.Now().Add(-time.Minute), middle)
		require.Contains(t, check("a.test", old, middle),
			"certificate has expired or is not yet valid")
		require.NotContains(t, check("a.test", old, middle), "x509")
	}
	{
		company := issueCertificate(t, pkix.Name{Organization: []string{"Acme Co"}}, expires, nil)
		require.Equal(t, "the issuer 'O=Acme Co' of the certificate is not known",
			check("a.test", company))
		nameless := issueCertificate(t, pkix.Name{}, expires, nil)
		require.Equal(t, "the issuer of the certificate is not known", check("a.test", nameless))
	}
}

func TestConnect_Proxy(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer listener.Close()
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
				} else if request.Header.Get("Proxy-Authorization") != "Basic dXNlcjpzZWNyZXQ=" {
					_, _ = connection.Write([]byte("HTTP/1.1 407 Denied\r\n\r\n"))
					return
				}
				_, _ = connection.Write([]byte("HTTP/1.1 200 Connection established\r\n\r\nhello"))
			}()
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	connection, err := Connect(ctx, listener.Addr().String(), "user", "secret", "a.test:80")
	require.NoError(t, err)
	data, err := io.ReadAll(connection)
	require.NoError(t, err)
	require.Equal(t, "hello", string(data))
	{
		_, err := ProxyDial(listener.Addr().String(), "user", "wrong")(ctx, "a.test:80")
		require.EqualError(t, err, "unexpected answer of proxy (407)")
		_, err = Connect(ctx, "127.0.0.1:1", "user", "secret", "a.test:80")
		require.ErrorContains(t, err, "failed to connect to probe listener '127.0.0.1:1'")
	}
}

func TestFetch_Stages(t *testing.T) {
	handler := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		require.Equal(t, "proximity", request.UserAgent())
		if request.URL.Path == "/slow" {
			time.Sleep(50 * time.Millisecond)
		}
		_, _ = io.WriteString(writer, "hello")
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	fetch := func(text string) (Marks, error) {
		address, err := url.Parse(text)
		require.NoError(t, err)
		dialer := net.Dialer{}
		connection, err := dialer.DialContext(ctx, "tcp", address.Host)
		require.NoError(t, err)
		defer connection.Close()
		return Fetch(ctx, connection, address, time.Now())
	}
	{
		server := httptest.NewServer(handler)
		defer server.Close()
		marks, err := fetch(server.URL + "/slow")
		require.NoError(t, err)
		require.Zero(t, marks.Handshake)
		require.GreaterOrEqual(t, marks.FirstByte, 50*time.Millisecond)
		require.GreaterOrEqual(t, marks.Done, marks.FirstByte)
		require.Equal(t, http.StatusOK, marks.Status)
		require.Equal(t, int64(5), marks.Size)
		require.Empty(t, marks.Untrusted)
		_, err = fetch(strings.Replace(server.URL, "http://", "https://", 1))
		require.ErrorContains(t, err, "failed to start TLS with")
	}
	{
		server := httptest.NewTLSServer(handler)
		defer server.Close()
		rootCAs = x509.NewCertPool()
		defer func() { rootCAs = nil }()
		marks, err := fetch(server.URL + "/")
		require.NoError(t, err)
		require.Positive(t, marks.Handshake)
		require.Equal(t, http.StatusOK, marks.Status)
		require.Equal(t, "the issuer 'O=Acme Co' of the certificate is not known", marks.Untrusted)
		rootCAs = server.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs
		marks, err = fetch(server.URL + "/slow")
		require.NoError(t, err)
		require.Positive(t, marks.Handshake)
		require.GreaterOrEqual(t, marks.FirstByte-marks.Handshake, 50*time.Millisecond)
		require.Equal(t, int64(5), marks.Size)
		require.Empty(t, marks.Untrusted)
	}
	{
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		require.NoError(t, err)
		defer listener.Close()
		go func() {
			if connection, err := listener.Accept(); err == nil {
				_, _ = bufio.NewReader(connection).ReadString('\n')
				connection.Close()
			}
		}()
		address, err := url.Parse("http://" + listener.Addr().String() + "/")
		require.NoError(t, err)
		connection, err := net.Dial("tcp", address.Host)
		require.NoError(t, err)
		defer connection.Close()
		_, err = Fetch(ctx, connection, address, time.Now())
		require.ErrorContains(t, err, "failed to read answer of")
	}
}

func TestLookup_Transports(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	plain, datagram, direct := startStream(t, false), startDatagram(t), DirectTransport()
	for _, text := range []string{"tcp://" + plain, datagram, "udp://" + datagram} {
		addresses, err := Lookup(ctx, direct, makeServer(t, text), "a.test")
		require.NoError(t, err)
		require.Equal(t, []string{"192.0.2.1", "192.0.2.2", "2001:db8::1"}, addresses)
	}
	{
		_, err := Lookup(ctx, direct, makeServer(t, datagram), "missing.test")
		require.EqualError(t, err, "name does not exist")
		_, err = Lookup(ctx, direct, makeServer(t, "tcp://"+plain), "missing.test")
		require.EqualError(t, err, "name does not exist")
		_, err = Lookup(ctx, direct, makeServer(t, datagram), "bad..name")
		require.EqualError(t, err, "invalid name 'bad..name'")
		_, err = Lookup(ctx, direct, config.DNSServer{Scheme: "dhcp"}, "a.test")
		require.EqualError(t, err, "DNS over 'dhcp' is not checked")
		_, err = Lookup(ctx, direct, makeServer(t, "tcp://127.0.0.1:1"), "a.test")
		require.ErrorContains(t, err, "connection refused")
	}
	{
		secure := startStream(t, true)
		addresses, err := Lookup(ctx, direct, makeServer(t, "tls://"+secure), "a.test")
		require.NoError(t, err)
		require.Len(t, addresses, 3)
		rootCAs = nil
		_, err = Lookup(ctx, direct, makeServer(t, "tls://"+secure), "a.test")
		require.ErrorContains(t, err, "failed to start TLS with '"+secure+"'")
	}
	{
		server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter,
			request *http.Request) {
			query, _ := io.ReadAll(request.Body)
			if request.Header.Get("Content-Type") != dnsMedia {
				http.Error(writer, "bad", http.StatusBadRequest)
				return
			}
			_, _ = writer.Write(answerFor(t, query))
		}))
		defer server.Close()
		rootCAs = server.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs
		defer func() { rootCAs = nil }()
		addresses, err := Lookup(ctx, direct, makeServer(t, server.URL+"/dns-query"), "a.test")
		require.NoError(t, err)
		require.Equal(t, []string{"192.0.2.1", "192.0.2.2", "2001:db8::1"}, addresses)
		_, err = Lookup(ctx, direct, makeServer(t, server.URL+"/dns-query"), "missing.test")
		require.EqualError(t, err, "name does not exist")
		dial := func(ctx context.Context, target string) (net.Conn, error) {
			return plainDial(ctx, server.Listener.Addr().String())
		}
		_, err = Lookup(ctx, Transport{Dial: dial}, makeServer(t, "https://dns.test/dns-query"),
			"a.test")
		require.ErrorContains(t, err, "failed to send DNS request")
		_, err = Lookup(ctx, direct, makeServer(t, "https://127.0.0.1:1/dns-query"), "a.test")
		require.ErrorContains(t, err, "connection refused")
	}
	{
		secure := startQUIC(t)
		defer func() { rootCAs = nil }()
		addresses, err := Lookup(ctx, direct, makeServer(t, "quic://"+secure), "a.test")
		require.NoError(t, err)
		require.Equal(t, []string{"192.0.2.1", "192.0.2.2", "2001:db8::1"}, addresses)
		_, err = Lookup(ctx, direct, makeServer(t, "quic://"+secure), "missing.test")
		require.EqualError(t, err, "name does not exist")
		_, err = Lookup(ctx, direct, makeServer(t, "quic://"+secure), "bad..name")
		require.EqualError(t, err, "invalid name 'bad..name'")
	}
	{
		addresses, err := Lookup(ctx, direct, makeServer(t, datagram), "lost.test")
		require.NoError(t, err)
		require.Len(t, addresses, 3)
		short, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
		defer cancel()
		_, err = Lookup(short, direct, makeServer(t, datagram), "silent.test")
		require.EqualError(t, err, "failed to ask DNS server '"+datagram+
			"': context deadline exceeded")
		short, cancel = context.WithTimeout(ctx, 300*time.Millisecond)
		defer cancel()
		_, err = Lookup(short, direct, makeServer(t, "quic://"+datagram), "a.test")
		require.ErrorContains(t, err, "failed to start QUIC with '"+datagram+"'")
	}
}

func TestParseAnswer_Problems(t *testing.T) {
	query, err := MakeQuery(7, "a.test.", TypeA)
	require.NoError(t, err)
	_, err = ParseAnswer(query[:5], 7)
	require.EqualError(t, err, "short DNS answer (5)")
	_, err = ParseAnswer(query, 8)
	require.EqualError(t, err, "unexpected DNS answer identifier")
	_, err = ParseAnswer(makeAnswer(t, query, 9), 7)
	require.EqualError(t, err, "DNS error code (9)")
	_, err = ParseAnswer(makeAnswer(t, query, 2), 7)
	require.EqualError(t, err, "server failure")
	full := makeAnswer(t, query, 0, []byte{192, 0, 2, 1})
	_, err = ParseAnswer(full[:len(full)-2], 7)
	require.EqualError(t, err, "truncated DNS answer")
	_, err = ParseAnswer(full[:len(query)+4], 7)
	require.EqualError(t, err, "truncated DNS answer")
	_, err = ParseAnswer(query[:14], 7)
	require.EqualError(t, err, "truncated DNS answer")
	addresses, err := ParseAnswer(full, 7)
	require.NoError(t, err)
	require.Equal(t, []string{"192.0.2.1"}, addresses)
	_, err = MakeQuery(1, strings.Repeat("a", 64)+".test", TypeA)
	require.Error(t, err)
}

func TestParsePing_Replies(t *testing.T) {
	output := "PING 192.0.2.1 (192.0.2.1) 56(84) bytes of data.\n" +
		"64 bytes from 192.0.2.1: icmp_seq=1 ttl=64 time=0.046 ms\n" +
		"64 bytes from 192.0.2.1: icmp_seq=3 ttl=64 time=12.5 ms\n\n" +
		"3 packets transmitted, 2 received, 33% packet loss, time 402ms\n"
	require.Equal(t, []Reply{{Sequence: 1, Time: 0.046}, {Sequence: 3, Time: 12.5}},
		ParsePing(output))
	require.Empty(t, ParsePing("ping: connect: Network is unreachable"))
}
