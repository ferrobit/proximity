package tools

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"proximity/internal/config"
)

type DialFunc func(ctx context.Context, target string) (net.Conn, error)

type Reply struct {
	Sequence int     `json:"sequence"`
	Time     float64 `json:"time"`
}

type Marks struct {
	Handshake time.Duration
	FirstByte time.Duration
	Done      time.Duration
	Status    int
	Size      int64
	Untrusted string
}

type bufferedConn struct {
	net.Conn
	reader *bufio.Reader
}

const (
	TypeA    = 1
	TypeAAAA = 28
)

const headerSize = 12
const maxLabel = 63
const maxMessage = 65535
const dnsMedia = "application/dns-message"
const answerTLS = "443"
const answerHTTP = "80"
const remoteAlert = "remote error"
const userAgent = "proximity"
const maxBody = 64 << 20

// NOTE: Certificates to trust for DNS over TLS and HTTPS; nil is the pool of the system.
var rootCAs *x509.CertPool

var replyPattern = regexp.MustCompile(`icmp_seq=(\d+) .*time=([\d.]+) ms`)
var rcodeNames = map[int]string{1: "format error", 2: "server failure", 3: "name does not exist",
	4: "not implemented", 5: "refused"}

// NOTE: The CONNECT of the probe listener of mihomo: the answer comes at once, the connection
// to the target is made after it, so a failure shows up as a closed connection.
func Connect(ctx context.Context, proxy string, user string, password string,
	target string) (net.Conn, error) {
	dialer := net.Dialer{}
	connection, err := dialer.DialContext(ctx, "tcp", proxy)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to probe listener '%v': %w", proxy, err)
	}
	credentials := base64.StdEncoding.EncodeToString([]byte(user + ":" + password))
	if result, err := Tunnel(ctx, connection, target, credentials); err != nil {
		connection.Close()
		return nil, err
	} else {
		return result, nil
	}
}

func Tunnel(ctx context.Context, connection net.Conn, target string,
	credentials string) (net.Conn, error) {
	if deadline, ok := ctx.Deadline(); ok {
		_ = connection.SetDeadline(deadline)
	}
	request := fmt.Sprintf("CONNECT %v HTTP/1.1\r\nHost: %v\r\n", target, target)
	if credentials != "" {
		request += "Proxy-Authorization: Basic " + credentials + "\r\n"
	}
	reader := bufio.NewReader(connection)
	if _, err := io.WriteString(connection, request+"\r\n"); err != nil {
		return nil, fmt.Errorf("failed to send request to '%v': %w", connection.RemoteAddr(), err)
	} else if response, err := http.ReadResponse(reader, nil); err != nil {
		return nil, fmt.Errorf("failed to read answer of '%v': %w", connection.RemoteAddr(), err)
	} else if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected answer of proxy (%v)", response.StatusCode)
	}
	return &bufferedConn{Conn: connection, reader: reader}, nil
}

// NOTE: A proxy answers CONNECT before it reaches the target, a real request tells that the
// target answers: port 443 gets a TLS handshake (the certificate is not checked, an alert is an
// answer too), port 80 an HTTP HEAD request. Other ports have no request to send.
func Answer(ctx context.Context, connection net.Conn, reader *bufio.Reader, target string) error {
	host, port, err := net.SplitHostPort(target)
	if err != nil {
		return fmt.Errorf("cannot parse %q as target: %w", target, err)
	} else if deadline, ok := ctx.Deadline(); ok {
		_ = connection.SetDeadline(deadline)
	}
	stream := &bufferedConn{Conn: connection, reader: reader}
	switch port {
	case answerTLS:
		var remote *net.OpError
		client := tls.Client(stream, &tls.Config{ServerName: host, InsecureSkipVerify: true})
		if err = client.HandshakeContext(ctx); err != nil && (!errors.As(err, &remote) ||
			remote.Op != remoteAlert) {
			return fmt.Errorf("failed to start TLS with '%v': %w", target, err)
		}
		return nil
	case answerHTTP:
		if _, err = fmt.Fprintf(stream, "HEAD / HTTP/1.1\r\nHost: %v\r\nConnection: close\r\n\r\n",
			host); err != nil {
			return fmt.Errorf("failed to send request to '%v': %w", target, err)
		} else if response, err := http.ReadResponse(reader, nil); err != nil {
			return fmt.Errorf("failed to read answer of '%v': %w", target, err)
		} else {
			response.Body.Close()
		}
		return nil
	default:
		return fmt.Errorf("no request for port '%v'", port)
	}
}

func Answers(target string) bool {
	_, port, _ := net.SplitHostPort(target)
	return port == answerTLS || port == answerHTTP
}

func ProxyDial(proxy string, user string, password string) DialFunc {
	return func(ctx context.Context, target string) (net.Conn, error) {
		return Connect(ctx, proxy, user, password, target)
	}
}

// NOTE: A plain server is asked over UDP and DNS over QUIC goes over UDP too: through the
// probe listener both use SOCKS5 UDP associate.
func Lookup(ctx context.Context, transport Transport, server config.DNSServer,
	name string) ([]string, error) {
	switch server.Scheme {
	case "", config.DNSUDP:
		return lookupDatagram(ctx, transport.Packet, server, name)
	case config.DNSTCP:
		return lookupStream(ctx, transport.Dial, server, name, false)
	case config.DNSTLS:
		return lookupStream(ctx, transport.Dial, server, name, true)
	case config.DNSHTTPS:
		return lookupHTTPS(ctx, transport.Dial, server, name)
	case config.DNSQUIC:
		return lookupQUIC(ctx, transport.Packet, server, name)
	default:
		return nil, fmt.Errorf("DNS over '%v' is not checked", server.Scheme)
	}
}

func MakeQuery(id uint16, name string, kind uint16) ([]byte, error) {
	result := []byte{byte(id >> 8), byte(id), 1, 0, 0, 1, 0, 0, 0, 0, 0, 0}
	for _, label := range strings.Split(strings.TrimSuffix(name, "."), ".") {
		if label == "" || len(label) > maxLabel {
			return nil, fmt.Errorf("invalid name '%v'", name)
		}
		result = append(result, byte(len(label)))
		result = append(result, label...)
	}
	return append(result, 0, byte(kind>>8), byte(kind), 0, 1), nil
}

func ParseAnswer(data []byte, id uint16) ([]string, error) {
	if len(data) < headerSize {
		return nil, fmt.Errorf("short DNS answer (%v)", len(data))
	} else if binary.BigEndian.Uint16(data) != id {
		return nil, errors.New("unexpected DNS answer identifier")
	} else if code := int(data[3] & 0x0f); code != 0 {
		if text, found := rcodeNames[code]; found {
			return nil, errors.New(text)
		}
		return nil, fmt.Errorf("DNS error code (%v)", code)
	}
	questions, answers := int(binary.BigEndian.Uint16(data[4:])),
		int(binary.BigEndian.Uint16(data[6:]))
	offset, result := headerSize, []string{}
	for range questions {
		if offset = skipName(data, offset) + 4; offset > len(data) {
			return nil, errors.New("truncated DNS answer")
		}
	}
	for range answers {
		if offset = skipName(data, offset); offset+10 > len(data) {
			return nil, errors.New("truncated DNS answer")
		}
		kind, length := binary.BigEndian.Uint16(data[offset:]),
			int(binary.BigEndian.Uint16(data[offset+8:]))
		if offset += 10; offset+length > len(data) {
			return nil, errors.New("truncated DNS answer")
		}
		if address, ok := netip.AddrFromSlice(data[offset : offset+length]); ok &&
			(kind == TypeA && length == 4 || kind == TypeAAAA && length == 16) {
			result = append(result, address.String())
		}
		offset += length
	}
	return result, nil
}

func ParsePing(output string) []Reply {
	result := []Reply{}
	for _, line := range strings.Split(output, "\n") {
		if match := replyPattern.FindStringSubmatch(line); match != nil {
			sequence, _ := strconv.Atoi(match[1])
			value, _ := strconv.ParseFloat(match[2], 64)
			result = append(result, Reply{Sequence: sequence, Time: value})
		}
	}
	return result
}

// NOTE: Marks count from started; Handshake stays zero for plain HTTP. The first byte is
// read before the answer is parsed, so the wait of the server is apart from the transfer.
// The request measures time, so a certificate that does not pass the check does not fail it:
// Untrusted names the reason, and the check runs after the last mark.
func Fetch(ctx context.Context, connection net.Conn, address *url.URL,
	started time.Time) (Marks, error) {
	result, state := Marks{}, tls.ConnectionState{}
	if deadline, ok := ctx.Deadline(); ok {
		_ = connection.SetDeadline(deadline)
	}
	if address.Scheme == "https" {
		client := tls.Client(connection, &tls.Config{ServerName: address.Hostname(),
			InsecureSkipVerify: true, NextProtos: []string{"http/1.1"}})
		if err := client.HandshakeContext(ctx); err != nil {
			return result, fmt.Errorf("failed to start TLS with '%v': %w", address.Host, err)
		}
		result.Handshake, connection, state = time.Since(started), client, client.ConnectionState()
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address.String(), nil)
	if err != nil {
		return result, fmt.Errorf("failed to create request '%v': %w", address, err)
	}
	request.Header.Set("User-Agent", userAgent)
	reader := bufio.NewReader(connection)
	if err = request.Write(connection); err != nil {
		return result, fmt.Errorf("failed to send request to '%v': %w", address.Host, err)
	} else if _, err = reader.Peek(1); err != nil {
		return result, fmt.Errorf("failed to read answer of '%v': %w", address.Host, err)
	}
	result.FirstByte = time.Since(started)
	response, err := http.ReadResponse(reader, request)
	if err != nil {
		return result, fmt.Errorf("failed to read answer of '%v': %w", address.Host, err)
	}
	defer response.Body.Close()
	result.Status = response.StatusCode
	if result.Size, err = io.Copy(io.Discard, io.LimitReader(response.Body, maxBody)); err != nil {
		return result, fmt.Errorf("failed to read body of '%v': %w", address.Host, err)
	}
	result.Done = time.Since(started)
	result.Untrusted = checkChain(state, address.Hostname())
	return result, nil
}

// NOTE: A browser may trust a certificate that this check does not: it has a store of its
// own and fetches an intermediate certificate that the server did not send.
func checkChain(state tls.ConnectionState, host string) string {
	if len(state.PeerCertificates) == 0 {
		return ""
	}
	var unknown x509.UnknownAuthorityError
	options := x509.VerifyOptions{Roots: rootCAs, DNSName: host, Intermediates: x509.NewCertPool()}
	for _, certificate := range state.PeerCertificates[1:] {
		options.Intermediates.AddCert(certificate)
	}
	last := state.PeerCertificates[len(state.PeerCertificates)-1]
	if _, err := state.PeerCertificates[0].Verify(options); err == nil {
		return ""
	} else if !errors.As(err, &unknown) {
		return strings.TrimPrefix(err.Error(), "x509: ")
	} else if issuer := cmp.Or(last.Issuer.CommonName, last.Issuer.String()); issuer == "" {
		return "the issuer of the certificate is not known"
	} else {
		return fmt.Sprintf("the issuer '%v' of the certificate is not known", issuer)
	}
}

func lookupStream(ctx context.Context, dialFunc DialFunc, server config.DNSServer, name string,
	secure bool) ([]string, error) {
	connection, err := dialFunc(ctx, server.Address())
	if err != nil {
		return nil, err
	}
	defer connection.Close()
	if deadline, ok := ctx.Deadline(); ok {
		_ = connection.SetDeadline(deadline)
	}
	if secure {
		client := tls.Client(connection, &tls.Config{ServerName: server.Host, RootCAs: rootCAs})
		if err = client.HandshakeContext(ctx); err != nil {
			return nil, fmt.Errorf("failed to start TLS with '%v': %w", server.Address(), err)
		}
		connection = client
	}
	result := []string{}
	for index, kind := range []uint16{TypeA, TypeAAAA} {
		id := uint16(index + 1)
		query, err := MakeQuery(id, name, kind)
		if err != nil {
			return nil, err
		}
		frame := binary.BigEndian.AppendUint16(nil, uint16(len(query)))
		if _, err = connection.Write(append(frame, query...)); err != nil {
			return nil, fmt.Errorf("failed to send DNS query to '%v': %w", server.Address(), err)
		}
		size := make([]byte, 2)
		if _, err = io.ReadFull(connection, size); err != nil {
			return nil, fmt.Errorf("failed to read DNS answer of '%v': %w", server.Address(), err)
		}
		answer := make([]byte, binary.BigEndian.Uint16(size))
		if _, err = io.ReadFull(connection, answer); err != nil {
			return nil, fmt.Errorf("failed to read DNS answer of '%v': %w", server.Address(), err)
		}
		addresses, err := ParseAnswer(answer, id)
		if err != nil {
			return nil, err
		}
		result = append(result, addresses...)
	}
	return result, nil
}

func lookupHTTPS(ctx context.Context, dialFunc DialFunc, server config.DNSServer,
	name string) ([]string, error) {
	transport := &http.Transport{DialContext: func(ctx context.Context, _ string,
		address string) (net.Conn, error) {
		return dialFunc(ctx, address)
	}, TLSClientConfig: &tls.Config{ServerName: server.Host, RootCAs: rootCAs}, DisableKeepAlives: true}
	defer transport.CloseIdleConnections()
	client := http.Client{Transport: transport}
	result := []string{}
	for _, kind := range []uint16{TypeA, TypeAAAA} {
		query, err := MakeQuery(0, name, kind)
		if err != nil {
			return nil, err
		}
		request, err := http.NewRequestWithContext(ctx, http.MethodPost,
			server.URL(config.DNSHTTPS), bytes.NewReader(query))
		if err != nil {
			return nil, fmt.Errorf("failed to create DNS request: %w", err)
		}
		request.Header.Set("Content-Type", dnsMedia)
		request.Header.Set("Accept", dnsMedia)
		response, err := client.Do(request)
		if err != nil {
			return nil, fmt.Errorf("failed to send DNS request: %w", err)
		}
		answer, err := io.ReadAll(io.LimitReader(response.Body, maxMessage))
		response.Body.Close()
		if err != nil {
			return nil, fmt.Errorf("failed to read DNS answer: %w", err)
		} else if response.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("unexpected DNS answer status (%v)", response.StatusCode)
		}
		addresses, err := ParseAnswer(answer, 0)
		if err != nil {
			return nil, err
		}
		result = append(result, addresses...)
	}
	return result, nil
}

func skipName(data []byte, offset int) int {
	for offset < len(data) {
		if length := int(data[offset]); length == 0 {
			return offset + 1
		} else if length&0xc0 == 0xc0 {
			return offset + 2
		} else {
			offset += length + 1
		}
	}
	return len(data) + 1
}

func (connection *bufferedConn) Read(buffer []byte) (int, error) {
	return connection.reader.Read(buffer)
}
