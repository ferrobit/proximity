package config

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"strings"

	"proximity/internal/wgconf"
)

type WireGuardPeer struct {
	Server       string
	Port         int
	PublicKey    string
	PresharedKey string
	AllowedIPs   []string
}

// WireGuardSetup is a WireGuard configuration as mihomo takes it: one IPv4 and one IPv6 address
// of the interface, one keepalive for all peers.
type WireGuardSetup struct {
	PrivateKey string
	IP         string
	IPv6       string
	MTU        int
	Keepalive  int
	Peers      []WireGuardPeer
}

const minWireGuardMTU = 576
const maxWireGuardMTU = 65535
const maxKeepalive = 65535
const keepaliveOff = "off"

// NOTE: A configuration with keys of AmneziaWG is refused: mihomo would take them, but the
// AmneziaWG outbound is the place for them. A bad value would stop the whole router, so every
// value mihomo reads is checked here.
func (options *WireGuardOptions) Setup() (WireGuardSetup, error) {
	parsed, err := wgconf.Parse(options.Config)
	if err != nil {
		return WireGuardSetup{}, fmt.Errorf("failed to check WireGuard configuration: %w", err)
	} else if keys := parsed.AmneziaKeys(); len(keys) != 0 {
		return WireGuardSetup{}, fmt.Errorf("WireGuard configuration has AmneziaWG keys (%v): "+
			"use an AmneziaWG outbound", strings.Join(keys, ", "))
	}
	result := WireGuardSetup{PrivateKey: parsed.InterfaceValue("PrivateKey"),
		Peers: []WireGuardPeer{}}
	for _, text := range parsed.Addresses() {
		address := interfaceAddress(text)
		if address.Is4() && result.IP == "" {
			result.IP = address.String()
		} else if address.Is6() && result.IPv6 == "" {
			result.IPv6 = address.String()
		}
	}
	if text := parsed.InterfaceValue("MTU"); text != "" {
		if result.MTU, err = strconv.Atoi(text); err != nil {
			return WireGuardSetup{}, fmt.Errorf("invalid WireGuard MTU '%v'", text)
		} else if err = validateRange("WireGuard MTU", result.MTU, minWireGuardMTU,
			maxWireGuardMTU); err != nil {
			return WireGuardSetup{}, err
		}
	}
	peers := parsed.Peers()
	for index, section := range peers {
		peer, keepalive, err := makeWireGuardPeer(section)
		if err == nil && len(peers) > 1 && len(peer.AllowedIPs) == 0 {
			err = errors.New("AllowedIPs does not exist")
		}
		if err != nil {
			return WireGuardSetup{}, fmt.Errorf("failed to check WireGuard peer %v: %w", index+1,
				err)
		}
		result.Peers = append(result.Peers, peer)
		if result.Keepalive == 0 {
			result.Keepalive = keepalive
		}
	}
	return result, nil
}

func makeWireGuardPeer(section wgconf.Config) (WireGuardPeer, int, error) {
	result := WireGuardPeer{PublicKey: section.PeerValue("PublicKey"),
		PresharedKey: section.PeerValue("PresharedKey"), AllowedIPs: section.AllowedIPs()}
	endpoint := section.PeerValue("Endpoint")
	if endpoint == "" {
		return WireGuardPeer{}, 0, errors.New("endpoint does not exist")
	}
	host, port, err := net.SplitHostPort(endpoint)
	if err != nil {
		return WireGuardPeer{}, 0, fmt.Errorf("failed to check Endpoint '%v': %w", endpoint, err)
	} else if result.Port, err = strconv.Atoi(port); err != nil {
		return WireGuardPeer{}, 0, fmt.Errorf("invalid port '%v'", port)
	} else if err = validateServer(host, result.Port); err != nil {
		return WireGuardPeer{}, 0, err
	}
	result.Server = host
	if result.PresharedKey != "" {
		if key, err := base64.StdEncoding.DecodeString(result.PresharedKey); err != nil ||
			len(key) != 32 {
			return WireGuardPeer{}, 0, errors.New("invalid PresharedKey: 32 bytes in base64 expected")
		}
	}
	keepalive := 0
	if text := section.PeerValue("PersistentKeepalive"); text != "" &&
		!strings.EqualFold(text, keepaliveOff) {
		if keepalive, err = strconv.Atoi(text); err != nil {
			return WireGuardPeer{}, 0, fmt.Errorf("invalid PersistentKeepalive '%v'", text)
		} else if err = validateRange("PersistentKeepalive", keepalive, 0,
			maxKeepalive); err != nil {
			return WireGuardPeer{}, 0, err
		}
	}
	return result, keepalive, nil
}

// NOTE: The prefix length of Address is dropped: mihomo adds /32 or /128 itself.
func interfaceAddress(text string) netip.Addr {
	if prefix, err := netip.ParsePrefix(text); err == nil {
		return prefix.Addr()
	}
	address, _ := netip.ParseAddr(text)
	return address
}
