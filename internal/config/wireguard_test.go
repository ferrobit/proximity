package config

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const otherKey = "AQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQE="

func TestAddOutbound_WireGuard(t *testing.T) {
	config := makeConfig(t)
	text := "[Interface]\nPrivateKey = " + sampleKey + "\nAddress = 10.0.0.2/24, 10.0.0.3, " +
		"fd00::2/64\nDNS = 10.0.0.1\nMTU = 1380\n[Peer]\nPublicKey = " + otherKey +
		"\nPresharedKey = " + otherKey + "\nAllowedIPs = 10.0.0.0/24, 192.168.1.0/24\n" +
		"Endpoint = home.example.com:51820\nPersistentKeepalive = 25\n"
	outbound, err := config.AddOutbound(Outbound{Type: TypeWireGuard,
		WireGuard: &WireGuardOptions{Config: text}})
	require.NoError(t, err)
	require.Equal(t, "WireGuard 1", outbound.ID)
	require.Equal(t, WireGuardOptions{Config: text}, *outbound.WireGuard)
	require.Equal(t, CarrierUDP, outbound.Carrier())
	require.False(t, outbound.IsProxy())
	require.False(t, outbound.IsTunnel())
	require.False(t, outbound.UsesDNS())
	require.False(t, outbound.UsesRoutes())
	require.Nil(t, outbound.Monitoring)
	require.Equal(t, []string{"home.example.com"}, outbound.Hosts())
	setup, err := outbound.WireGuard.Setup()
	require.NoError(t, err)
	require.Equal(t, WireGuardSetup{PrivateKey: sampleKey, IP: "10.0.0.2", IPv6: "fd00::2",
		MTU: 1380, Keepalive: 25, Peers: []WireGuardPeer{{Server: "home.example.com",
			Port: 51820, PublicKey: otherKey, PresharedKey: otherKey,
			AllowedIPs: []string{"10.0.0.0/24", "192.168.1.0/24"}}}}, setup)
	{
		clone := outbound.Clone()
		clone.WireGuard.Config = "x"
		require.Equal(t, text, outbound.WireGuard.Config)
	}
	{
		options := WireGuardOptions{}
		require.NoError(t, json.Unmarshal([]byte(`{"config":"x"}`), &options))
		require.Equal(t, WireGuardOptions{Config: "x", UseDNS: true}, options)
		require.ErrorContains(t, json.Unmarshal([]byte(`{"config":1}`), &options),
			"failed to decode WireGuard options")
		outbound, err := config.AddOutbound(Outbound{Type: TypeWireGuard})
		require.ErrorContains(t, err, "failed to check WireGuard configuration")
		require.Empty(t, outbound.ID)
	}
	{
		two := "[Interface]\nPrivateKey = " + sampleKey + "\nAddress = fd00::2\n[Peer]\n" +
			"PublicKey = " + sampleKey + "\nEndpoint = [2001:db8::1]:51820\nAllowedIPs = ::/0\n" +
			"PersistentKeepalive = off\n[Peer]\nPublicKey = " + otherKey +
			"\nEndpoint = 192.0.2.1:443\nAllowedIPs = 10.1.0.0/16\nPersistentKeepalive = 15\n"
		outbound, err := config.AddOutbound(Outbound{Type: TypeWireGuard,
			WireGuard: &WireGuardOptions{Config: two, UseDNS: true}})
		require.NoError(t, err)
		require.True(t, outbound.UsesDNS())
		require.Empty(t, outbound.Hosts())
		setup, err := outbound.WireGuard.Setup()
		require.NoError(t, err)
		require.Equal(t, WireGuardSetup{PrivateKey: sampleKey, IPv6: "fd00::2", Keepalive: 15,
			Peers: []WireGuardPeer{{Server: "2001:db8::1", Port: 51820, PublicKey: sampleKey,
				AllowedIPs: []string{"::/0"}}, {Server: "192.0.2.1", Port: 443,
				PublicKey: otherKey, AllowedIPs: []string{"10.1.0.0/16"}}}}, setup)
	}
	for _, item := range []struct {
		old     string
		new     string
		message string
	}{
		{"MTU = 1380", "Jc = 4\nH1 = 1", "WireGuard configuration has AmneziaWG keys (Jc, H1): " +
			"use an AmneziaWG outbound"},
		{"MTU = 1380", "MTU = big", "invalid WireGuard MTU 'big'"},
		{"MTU = 1380", "MTU = 100", "invalid WireGuard MTU (100), expected 576..65535"},
		{"PresharedKey = " + otherKey, "PresharedKey = short", "failed to check WireGuard " +
			"peer 1: invalid PresharedKey: 32 bytes in base64 expected"},
		{"home.example.com:51820", "home.example.com:x", "invalid port 'x'"},
		{"home.example.com:51820", "home.example.com:0", "invalid port (0)"},
		{"home.example.com:51820", "bad_name:51820", "invalid server address 'bad_name'"},
		{"PersistentKeepalive = 25", "PersistentKeepalive = soon",
			"invalid PersistentKeepalive 'soon'"},
		{"PersistentKeepalive = 25", "PersistentKeepalive = 70000",
			"invalid PersistentKeepalive (70000), expected 0..65535"},
		{"Endpoint = home.example.com:51820\n", "", "peer Endpoint does not exist"},
		{"DNS = 10.0.0.1", "[Peer]\nPublicKey = " + otherKey + "\nAllowedIPs = 10.9.0.0/16",
			"failed to check WireGuard peer 1: endpoint does not exist"},
		{"PersistentKeepalive = 25\n", "[Peer]\nPublicKey = " + sampleKey +
			"\nEndpoint = 192.0.2.9:1\n", "failed to check WireGuard peer 2: AllowedIPs does not exist"},
	} {
		changed := strings.Replace(text, item.old, item.new, 1)
		require.NotEqual(t, text, changed, item.old)
		_, err := config.AddOutbound(Outbound{Type: TypeWireGuard,
			WireGuard: &WireGuardOptions{Config: changed}})
		require.ErrorContains(t, err, item.message)
	}
}
