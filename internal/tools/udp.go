package tools

import (
	"context"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"slices"
	"strconv"
	"time"

	"golang.org/x/net/quic"

	"proximity/internal/config"
)

type Transport struct {
	Dial   DialFunc
	Packet DialFunc
}

type socksPacket struct {
	net.Conn
	control net.Conn
	header  []byte
	buffer  []byte
}

type datagramConn struct {
	net.Conn
	peer *net.UDPAddr
}

const socksVersion = 5
const socksPassword = 2
const socksNoAuth = 0
const socksCommand = 3
const datagramAttempts = 3
const datagramWait = 1500 * time.Millisecond
const quicPlaceholder = "192.0.2.1"
const quicCloseTimeout = time.Second
const askName = "proximity.invalid"

var socksReplies = map[byte]string{1: "general failure", 2: "connection not allowed",
	3: "network unreachable", 4: "host unreachable", 5: "connection refused", 6: "TTL expired",
	7: "command not supported", 8: "address type not supported"}

func ProxyTransport(proxy string, user string, password string, sources []int) Transport {
	return Transport{Dial: ProxyDial(proxy, user, password),
		Packet: func(ctx context.Context, target string) (net.Conn, error) {
			return Associate(ctx, proxy, user, password, sources, target)
		}}
}

func DirectTransport() Transport {
	dialer := net.Dialer{}
	return Transport{Dial: func(ctx context.Context, target string) (net.Conn, error) {
		return dialer.DialContext(ctx, "tcp", target)
	}, Packet: func(ctx context.Context, target string) (net.Conn, error) {
		return dialer.DialContext(ctx, "udp", target)
	}}
}

// NOTE: SOCKS5 UDP associate (RFC 1928): the TCP control connection keeps the association
// alive, the datagrams go to the relay address with a header naming the target. sources are
// the local UDP ports to send from, the first free one is taken (none: any port); the router
// chooses the outbound by it.
func Associate(ctx context.Context, proxy string, user string, password string, sources []int,
	target string) (net.Conn, error) {
	header, err := socksHeader(target)
	if err != nil {
		return nil, err
	}
	dialer := net.Dialer{}
	control, err := dialer.DialContext(ctx, "tcp", proxy)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to probe listener '%v': %w", proxy, err)
	}
	dispose := true
	defer func() {
		if dispose {
			control.Close()
		}
	}()
	if deadline, ok := ctx.Deadline(); ok {
		_ = control.SetDeadline(deadline)
	}
	relay, err := socksAssociate(control, user, password)
	if err != nil {
		return nil, fmt.Errorf("failed to associate UDP with '%v': %w", proxy, err)
	} else if relay.Addr().IsUnspecified() {
		host, _, _ := net.SplitHostPort(proxy)
		if address, err := netip.ParseAddr(host); err == nil {
			relay = netip.AddrPortFrom(address, relay.Port())
		}
	}
	connection, err := bindUDP(sources, relay)
	if err != nil {
		return nil, err
	}
	_ = control.SetDeadline(time.Time{})
	dispose = false
	return &socksPacket{Conn: connection, control: control, header: header,
		buffer: make([]byte, maxMessage+len(header))}, nil
}

// NOTE: Any answer counts, "name does not exist" too: the question is whether the server
// answers at all, not whether it knows the name.
func Ask(ctx context.Context, packetFunc DialFunc, target string) error {
	connection, err := packetFunc(ctx, target)
	if err != nil {
		return fmt.Errorf("failed to connect to DNS server '%v': %w", target, err)
	}
	defer connection.Close()
	if query, err := MakeQuery(1, askName, TypeA); err != nil {
		return err
	} else if _, err = exchangeDatagram(ctx, connection, query,
		make([]byte, maxMessage)); err != nil {
		return fmt.Errorf("failed to ask DNS server '%v': %w", target, err)
	}
	return nil
}

func bindUDP(sources []int, relay netip.AddrPort) (*net.UDPConn, error) {
	var err error
	for _, port := range append(slices.Clone(sources), 0)[:max(len(sources), 1)] {
		var connection *net.UDPConn
		if connection, err = net.DialUDP("udp", &net.UDPAddr{Port: port},
			net.UDPAddrFromAddrPort(relay)); err == nil {
			return connection, nil
		}
	}
	return nil, fmt.Errorf("failed to connect to UDP relay '%v': %w", relay, err)
}

func socksHeader(target string) ([]byte, error) {
	host, text, err := net.SplitHostPort(target)
	if err != nil {
		return nil, fmt.Errorf("cannot parse %q as target: %w", target, err)
	}
	port, err := strconv.ParseUint(text, 10, 16)
	if err != nil {
		return nil, fmt.Errorf("cannot parse %q as port: %w", text, err)
	}
	result := []byte{0, 0, 0}
	if address, err := netip.ParseAddr(host); err == nil && address.Is4() {
		result = append(append(result, 1), address.AsSlice()...)
	} else if err == nil {
		result = append(append(result, 4), address.AsSlice()...)
	} else if len(host) == 0 || len(host) > 255 {
		return nil, fmt.Errorf("invalid host '%v'", host)
	} else {
		result = append(append(result, 3, byte(len(host))), host...)
	}
	return binary.BigEndian.AppendUint16(result, uint16(port)), nil
}

func socksAssociate(control net.Conn, user string, password string) (netip.AddrPort, error) {
	method := byte(socksNoAuth)
	if user != "" {
		method = socksPassword
	}
	answer := make([]byte, 2)
	if _, err := control.Write([]byte{socksVersion, 1, method}); err != nil {
		return netip.AddrPort{}, fmt.Errorf("failed to send greeting: %w", err)
	} else if _, err = io.ReadFull(control, answer); err != nil {
		return netip.AddrPort{}, fmt.Errorf("failed to read greeting: %w", err)
	} else if answer[0] != socksVersion || answer[1] != method {
		return netip.AddrPort{}, fmt.Errorf("unexpected authentication method (%v)", answer[1])
	}
	if method == socksPassword {
		request := append([]byte{1, byte(len(user))}, user...)
		request = append(append(request, byte(len(password))), password...)
		if _, err := control.Write(request); err != nil {
			return netip.AddrPort{}, fmt.Errorf("failed to send credentials: %w", err)
		} else if _, err = io.ReadFull(control, answer); err != nil {
			return netip.AddrPort{}, fmt.Errorf("failed to read authentication: %w", err)
		} else if answer[1] != 0 {
			return netip.AddrPort{}, errors.New("invalid user name or password")
		}
	}
	reply := make([]byte, 4)
	if _, err := control.Write([]byte{socksVersion, socksCommand, 0, 1, 0, 0, 0, 0, 0,
		0}); err != nil {
		return netip.AddrPort{}, fmt.Errorf("failed to send request: %w", err)
	} else if _, err = io.ReadFull(control, reply); err != nil {
		return netip.AddrPort{}, fmt.Errorf("failed to read reply: %w", err)
	} else if reply[1] != 0 {
		if text, found := socksReplies[reply[1]]; found {
			return netip.AddrPort{}, errors.New(text)
		}
		return netip.AddrPort{}, fmt.Errorf("unexpected reply (%v)", reply[1])
	}
	size := map[byte]int{1: 4, 4: 16}[reply[3]]
	if size == 0 {
		return netip.AddrPort{}, fmt.Errorf("unexpected relay address type (%v)", reply[3])
	}
	data := make([]byte, size+2)
	if _, err := io.ReadFull(control, data); err != nil {
		return netip.AddrPort{}, fmt.Errorf("failed to read relay address: %w", err)
	}
	address, _ := netip.AddrFromSlice(data[:size])
	return netip.AddrPortFrom(address, binary.BigEndian.Uint16(data[size:])), nil
}

func lookupDatagram(ctx context.Context, packetFunc DialFunc, server config.DNSServer,
	name string) ([]string, error) {
	connection, err := packetFunc(ctx, server.Address())
	if err != nil {
		return nil, err
	}
	defer connection.Close()
	result, buffer := []string{}, make([]byte, maxMessage)
	for index, kind := range []uint16{TypeA, TypeAAAA} {
		id := uint16(index + 1)
		query, err := MakeQuery(id, name, kind)
		if err != nil {
			return nil, err
		}
		answer, err := exchangeDatagram(ctx, connection, query, buffer)
		if err != nil {
			return nil, fmt.Errorf("failed to ask DNS server '%v': %w", server.Address(), err)
		}
		addresses, err := ParseAnswer(answer, id)
		if err != nil {
			return nil, err
		}
		result = append(result, addresses...)
	}
	return result, nil
}

// NOTE: A datagram may be lost: the query is sent again after datagramWait, an answer with
// another identifier (a late one) is skipped.
func exchangeDatagram(ctx context.Context, connection net.Conn, query []byte,
	buffer []byte) ([]byte, error) {
	for range datagramAttempts {
		deadline := time.Now().Add(datagramWait)
		if err := ctx.Err(); err != nil {
			return nil, err
		} else if limit, ok := ctx.Deadline(); ok && !limit.After(time.Now()) {
			return nil, context.DeadlineExceeded
		} else if ok && limit.Before(deadline) {
			deadline = limit
		}
		_ = connection.SetDeadline(deadline)
		if _, err := connection.Write(query); err != nil {
			return nil, fmt.Errorf("failed to send query: %w", err)
		}
		for {
			count, err := connection.Read(buffer)
			if errors.Is(err, os.ErrDeadlineExceeded) {
				break
			} else if err != nil {
				return nil, fmt.Errorf("failed to read answer: %w", err)
			} else if count >= 2 && buffer[0] == query[0] && buffer[1] == query[1] {
				return buffer[:count], nil
			}
		}
	}
	return nil, fmt.Errorf("no answer after %v attempts", datagramAttempts)
}

// NOTE: DNS over QUIC (RFC 9250): one stream per query, the message identifier is 0. The
// address given to QUIC is only a label when the server is a name: every datagram goes to the
// target of packetFunc, which the proxy resolves.
func lookupQUIC(ctx context.Context, packetFunc DialFunc, server config.DNSServer,
	name string) ([]string, error) {
	connection, closeFunc, err := dialQUIC(ctx, packetFunc, server.Address(), &tls.Config{
		ServerName: server.Host, RootCAs: rootCAs, NextProtos: []string{"doq"},
		MinVersion: tls.VersionTLS13})
	defer closeFunc()
	if err != nil {
		return nil, err
	}
	result := []string{}
	for _, kind := range []uint16{TypeA, TypeAAAA} {
		query, err := MakeQuery(0, name, kind)
		if err != nil {
			return nil, err
		}
		answer, err := exchangeStream(ctx, connection, query)
		if err != nil {
			return nil, fmt.Errorf("failed to ask DNS server '%v': %w", server.Address(), err)
		}
		addresses, err := ParseAnswer(answer, 0)
		if err != nil {
			return nil, err
		}
		result = append(result, addresses...)
	}
	return result, nil
}

func exchangeStream(ctx context.Context, connection *quic.Conn, query []byte) ([]byte, error) {
	stream, err := connection.NewStream(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to open stream: %w", err)
	}
	defer stream.Close()
	stream.SetReadContext(ctx)
	stream.SetWriteContext(ctx)
	frame := binary.BigEndian.AppendUint16(nil, uint16(len(query)))
	size := make([]byte, 2)
	if _, err = stream.Write(append(frame, query...)); err != nil {
		return nil, fmt.Errorf("failed to send query: %w", err)
	} else if err = stream.CloseWrite(); err != nil {
		return nil, fmt.Errorf("failed to send query: %w", err)
	} else if _, err = io.ReadFull(stream, size); err != nil {
		return nil, fmt.Errorf("failed to read answer: %w", err)
	}
	result := make([]byte, binary.BigEndian.Uint16(size))
	if _, err = io.ReadFull(stream, result); err != nil {
		return nil, fmt.Errorf("failed to read answer: %w", err)
	}
	return result, nil
}

// NOTE: A QUIC handshake with the target (HTTP/3 offered) tells that UDP passes the way to it;
// the certificate is not checked, only the answer counts.
func Handshake(ctx context.Context, packetFunc DialFunc, target string) error {
	host, _, err := net.SplitHostPort(target)
	if err != nil {
		return fmt.Errorf("cannot parse %q as target: %w", target, err)
	}
	return HandshakeAs(ctx, packetFunc, target, host)
}

// HandshakeAs is Handshake with the server name given apart from the target, which may be an
// address.
func HandshakeAs(ctx context.Context, packetFunc DialFunc, target string, name string) error {
	_, closeFunc, err := dialQUIC(ctx, packetFunc, target, &tls.Config{ServerName: name,
		InsecureSkipVerify: true, NextProtos: []string{"h3"}, MinVersion: tls.VersionTLS13})
	defer closeFunc()
	return err
}

func dialQUIC(ctx context.Context, packetFunc DialFunc, target string,
	settings *tls.Config) (*quic.Conn, func(), error) {
	host, port, err := net.SplitHostPort(target)
	if err != nil {
		return nil, nilCloseFunc, fmt.Errorf("cannot parse %q as target: %w", target, err)
	}
	connection, err := packetFunc(ctx, target)
	if err != nil {
		return nil, nilCloseFunc, err
	}
	peer := net.JoinHostPort(quicPlaceholder, port)
	if address, err := netip.ParseAddr(host); err == nil {
		peer = net.JoinHostPort(address.Unmap().String(), port)
	}
	address, err := netip.ParseAddrPort(peer)
	if err != nil {
		connection.Close()
		return nil, nilCloseFunc, fmt.Errorf("cannot parse %q as address: %w", peer, err)
	}
	packet := &datagramConn{Conn: connection, peer: net.UDPAddrFromAddrPort(address)}
	endpoint, err := quic.NewEndpoint(packet, &quic.Config{TLSConfig: settings})
	if err != nil {
		connection.Close()
		return nil, nilCloseFunc, fmt.Errorf("failed to create QUIC endpoint: %w", err)
	}
	closeEndpoint := func() {
		ctx, cancel := context.WithTimeout(context.Background(), quicCloseTimeout)
		defer cancel()
		_ = endpoint.Close(ctx)
		connection.Close()
	}
	result, err := endpoint.Dial(ctx, "udp", peer, &quic.Config{TLSConfig: settings})
	if err != nil {
		closeEndpoint()
		return nil, nilCloseFunc, fmt.Errorf("failed to start QUIC with '%v': %w", target, err)
	}
	return result, func() {
		result.Abort(nil)
		closeEndpoint()
	}, nil
}

func nilCloseFunc() {
}

func (packet *socksPacket) Write(buffer []byte) (int, error) {
	if _, err := packet.Conn.Write(append(packet.header[:len(packet.header):len(packet.header)],
		buffer...)); err != nil {
		return 0, err
	}
	return len(buffer), nil
}

func (packet *socksPacket) Read(buffer []byte) (int, error) {
	for {
		count, err := packet.Conn.Read(packet.buffer)
		if err != nil {
			return 0, err
		} else if offset := socksSkip(packet.buffer[:count]); offset > 0 {
			return copy(buffer, packet.buffer[offset:count]), nil
		}
	}
}

func (packet *socksPacket) Close() error {
	packet.control.Close()
	return packet.Conn.Close()
}

func socksSkip(data []byte) int {
	if len(data) < 4 || data[2] != 0 {
		return 0
	}
	result := map[byte]int{1: 4 + 4 + 2, 4: 4 + 16 + 2}[data[3]]
	if data[3] == 3 && len(data) > 4 {
		result = 4 + 1 + int(data[4]) + 2
	}
	if result == 0 || result > len(data) {
		return 0
	}
	return result
}

func (packet *datagramConn) ReadFrom(buffer []byte) (int, net.Addr, error) {
	count, err := packet.Read(buffer)
	return count, packet.peer, err
}

func (packet *datagramConn) WriteTo(buffer []byte, _ net.Addr) (int, error) {
	return packet.Write(buffer)
}
