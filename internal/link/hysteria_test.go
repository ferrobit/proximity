package link

import (
	"context"
	"crypto/tls"
	"net"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"golang.org/x/net/quic"

	"proximity/internal/config"
	"proximity/internal/tools"
)

type salamanderPacket struct {
	net.PacketConn
	password string
}

func (packet *salamanderPacket) ReadFrom(buffer []byte) (int, net.Addr, error) {
	for {
		count, address, err := packet.PacketConn.ReadFrom(buffer)
		if err != nil {
			return 0, nil, err
		} else if decoded, ok := tools.SalamanderDecode(buffer[:count], packet.password); ok {
			return copy(buffer, decoded), address, nil
		}
	}
}

func (packet *salamanderPacket) WriteTo(buffer []byte, address net.Addr) (int, error) {
	if _, err := packet.PacketConn.WriteTo(tools.SalamanderEncode(buffer, packet.password),
		address); err != nil {
		return 0, err
	}
	return len(buffer), nil
}

// NOTE: A QUIC server like the one of Hysteria2 (HTTP/3), obfuscated by Salamander when a
// password is given.
func startHysteria(t *testing.T, password string) int {
	server := httptest.NewUnstartedServer(nil)
	server.StartTLS()
	certificate := server.TLS.Certificates[0]
	server.Close()
	connection, err := net.ListenPacket("udp", "127.0.0.1:0")
	require.NoError(t, err)
	var packet net.PacketConn = connection
	if password != "" {
		packet = &salamanderPacket{PacketConn: connection, password: password}
	}
	endpoint, err := quic.NewEndpoint(packet, &quic.Config{TLSConfig: &tls.Config{
		Certificates: []tls.Certificate{certificate}, NextProtos: []string{"h3"},
		MinVersion: tls.VersionTLS13}})
	require.NoError(t, err)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = endpoint.Close(ctx)
		connection.Close()
	})
	go func() {
		for {
			if _, err := endpoint.Accept(context.Background()); err != nil {
				return
			}
		}
	}()
	return connection.LocalAddr().(*net.UDPAddr).Port
}

func TestManager_Hysteria2(t *testing.T) {
	tools, directory := makeTools(t)
	plain, obfuscated := startHysteria(t, ""), startHysteria(t, "mask")
	closed, err := net.ListenPacket("udp", "127.0.0.1:0")
	require.NoError(t, err)
	unused := closed.LocalAddr().(*net.UDPAddr).Port
	closed.Close()
	manager, err := NewManager(Options{Directory: filepath.Join(directory, "run"), Tools: tools,
		Resolve: func(_ context.Context, _ string) ([]string, error) {
			return []string{"127.0.0.1"}, nil
		}})
	require.NoError(t, err)
	manager.SetActive(true, config.Config{})
	defer manager.Close()
	outbound := func(id string, slot int, options config.Hysteria2Options) config.Outbound {
		options.Password = "secret"
		return config.Outbound{ID: id, Type: config.TypeHysteria2, Enabled: true, Slot: slot,
			Hysteria2: &options}
	}
	manager.Apply([]config.Outbound{
		outbound("P", 1, config.Hysteria2Options{Server: "hy.example.com", Port: plain}),
		outbound("O", 2, config.Hysteria2Options{Server: "127.0.0.1", Port: 1,
			Ports: strconv.Itoa(obfuscated) + "-65535", Obfs: config.ObfsSalamander,
			ObfsPassword: "mask", SNI: "cdn.example.com"}),
		outbound("W", 3, config.Hysteria2Options{Server: "127.0.0.1", Port: obfuscated,
			Obfs: config.ObfsSalamander, ObfsPassword: "wrong"}),
		outbound("C", 4, config.Hysteria2Options{Server: "127.0.0.1", Port: unused}),
	}, config.Settings{ProbeTarget: "127.0.0.1:1", CheckInterval: 5, ConnectivityChecks: true})
	status := waitState(t, manager, "P", StateUp)
	require.Equal(t, "hy.example.com:"+strconv.Itoa(plain), status.Gateway)
	status = waitState(t, manager, "O", StateUp)
	require.Equal(t, "127.0.0.1:"+strconv.Itoa(obfuscated), status.Gateway,
		"the first port of the range is checked")
	status = waitState(t, manager, "W", StateFailed)
	require.Contains(t, status.Message, "failed to check '127.0.0.1:"+strconv.Itoa(obfuscated)+"'")
	status = waitState(t, manager, "C", StateFailed)
	require.Contains(t, status.Message, "failed to start QUIC")
}
