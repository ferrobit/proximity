package router

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/netip"
	"slices"
	"strconv"
	"strings"

	"proximity/internal/config"
	"proximity/internal/link"
	"proximity/internal/rules"
)

type NetworksFunc func(code string) ([]netip.Prefix, error)

type proxyGroup struct {
	Name     string   `json:"name"`
	Type     string   `json:"type"`
	Proxies  []string `json:"proxies"`
	URL      string   `json:"url,omitempty"`
	Interval int      `json:"interval,omitempty"`
	Timeout  int      `json:"timeout,omitempty"`
}

type tunSection struct {
	Enable     bool     `json:"enable"`
	Device     string   `json:"device"`
	Stack      string   `json:"stack"`
	AutoRoute  bool     `json:"auto-route"`
	AutoDetect bool     `json:"auto-detect-interface"`
	DNSHijack  []string `json:"dns-hijack,omitempty"`
}

type sniffPorts struct {
	Ports []string `json:"ports"`
}

type snifferSection struct {
	Enable       bool                  `json:"enable"`
	OverrideDest bool                  `json:"override-destination"`
	Sniff        map[string]sniffPorts `json:"sniff"`
}

type listenerUser struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type listener struct {
	Name        string         `json:"name"`
	Type        string         `json:"type"`
	Port        int            `json:"port"`
	Listen      string         `json:"listen"`
	UDP         bool           `json:"udp"`
	Users       []listenerUser `json:"users"`
	Certificate string         `json:"certificate,omitempty"`
	PrivateKey  string         `json:"private-key,omitempty"`
}

type Options struct {
	Socket       string
	Capture      bool
	ProxyBind    string
	ProbePort    int
	ProbeSecret  string
	ProbeSource  int
	StaticPort   int
	StaticSecret string
	Hosts        map[string][]string
	System       []string
}

type Layout struct {
	Origins  []string
	Probe    map[string]string
	Sources  map[string]int
	Shadowed map[string]string
}

type document struct {
	MixedPort   int                     `json:"mixed-port"`
	AllowLan    bool                    `json:"allow-lan"`
	BindAddress string                  `json:"bind-address"`
	Mode        string                  `json:"mode"`
	LogLevel    string                  `json:"log-level"`
	IPv6        bool                    `json:"ipv6"`
	Controller  string                  `json:"external-controller-unix"`
	FindProcess string                  `json:"find-process-mode"`
	GeoUpdate   bool                    `json:"geo-auto-update"`
	Profile     map[string]bool         `json:"profile"`
	RoutingMark int                     `json:"routing-mark,omitempty"`
	Tun         *tunSection             `json:"tun,omitempty"`
	Sniffer     *snifferSection         `json:"sniffer,omitempty"`
	DNS         *dnsSection             `json:"dns,omitempty"`
	Hosts       map[string]any          `json:"hosts,omitempty"`
	Providers   map[string]ruleProvider `json:"rule-providers,omitempty"`
	Listeners   []listener              `json:"listeners,omitempty"`
	Proxies     []map[string]any        `json:"proxies"`
	Groups      []proxyGroup            `json:"proxy-groups"`
	Rules       []string                `json:"rules"`
}

type buildState struct {
	config    config.Config
	links     map[string]link.Status
	document  document
	variants  map[string][]rules.Variant
	active    map[string]bool
	warnings  []string
	entries   []dnsEntry
	cache     map[string][]dnsUpstream
	origins   []string
	probe     map[string]string
	sources   map[string]int
	claims    map[rules.Key]string
	shadowed  map[string]string
	providers map[string]ruleProvider
	capture   bool
	servers   []string
	fallback  bool
}

const secureSuffix = "~https"
const fileSuffix = "~ftp"
const securePort = 443
const filePort = 21
const healthTimeout = 5000
const listenAll = "0.0.0.0"
const listenDual = "::"
const OriginDefault = "default"
const originInbound = "inbound:"
const ProbeListener = "proximity-probe"
const probeUser = "probe"
const ProbeSourceSize = 8
const listenLocal = "127.0.0.1"

var fallbackServers = []string{"1.1.1.1", "8.8.8.8"}

func Generate(snapshot config.Config, links map[string]link.Status, options Options) ([]byte,
	[]string, error) {
	state := build(snapshot, links, options)
	buffer := bytes.Buffer{}
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(state.document); err != nil {
		return nil, nil, fmt.Errorf("failed to encode router configuration: %w", err)
	}
	return buffer.Bytes(), state.warnings, nil
}

// NOTE: Origins hold one entry per rule of the generated configuration, in the same order: the
// key of the route, the inbound or the default target that produced the rule, empty for the
// rules of the probe listener. Probe maps an outbound (or DIRECT) to its user on that listener,
// Sources to the first of its ProbeSourceSize local UDP ports.
func Describe(snapshot config.Config, links map[string]link.Status, options Options) Layout {
	state := build(snapshot, links, options)
	return Layout{Origins: state.origins, Probe: state.probe, Sources: state.sources,
		Shadowed: state.shadowed}
}

func InboundOrigin(id string) string {
	return originInbound + id
}

func Owner(name string) string {
	return strings.TrimSuffix(strings.TrimSuffix(name, secureSuffix), fileSuffix)
}

func Items(snapshot config.Config) []rules.Item {
	result := []rules.Item{}
	for index, route := range snapshot.Routes {
		if parsed, err := rules.Parse(route.Directive, route.Params); err == nil &&
			route.Enabled {
			result = append(result, rules.Item{Key: route.Key, Label: routeLabel(route, index),
				Directive: route.Directive, Target: route.Target, Rules: parsed})
		}
	}
	return result
}

func Used(snapshot config.Config) map[string]bool {
	result := map[string]bool{snapshot.Settings.DefaultTarget: true}
	for _, route := range snapshot.Routes {
		if route.Enabled {
			result[route.Target] = true
		}
	}
	for _, fallback := range snapshot.Fallbacks {
		if !fallback.Enabled || !result[fallback.ID] {
			continue
		}
		for _, id := range fallback.Outbounds {
			result[id] = true
		}
	}
	return result
}

// NOTE: An echo request has no domain, port or transport, so only IP rules decide by its
// address; GEOIP is checked by the networks of the country. A rule that may match an address
// but cannot be checked here (IP-ASN, a source, a process, GEOIP without the database) with a
// target that is not direct closes the list with a drop. A tunnel target (OpenVPN, AmneziaWG)
// carries ping in the routing table of its outbound.
func Ping(snapshot config.Config, links map[string]link.Status,
	networksFunc NetworksFunc) []link.PingRule {
	state := &buildState{config: snapshot, links: links, variants: map[string][]rules.Variant{},
		active: map[string]bool{config.TargetDirect: true, config.TargetReject: true}}
	state.buildProxies(Options{})
	state.buildGroups()
	result := []link.PingRule{}
	for _, route := range snapshot.Routes {
		parsed, err := rules.Parse(route.Directive, route.Params)
		if !route.Enabled || !state.active[route.Target] || err != nil {
			continue
		}
		allow, table := state.direct(route.Target), state.table(route.Target)
		for _, rule := range parsed {
			switch rule.Directive {
			case rules.IPCIDR, rules.IPCIDR6:
				if prefix, err := netip.ParsePrefix(rule.Value); err == nil && rule.Port == 0 {
					result = append(result, link.PingRule{Prefix: prefix.Masked(), Allow: allow,
						Table: table})
				}
			case rules.GeoIP:
				if rule.Port != 0 {
					continue
				} else if networks, err := lookupNetworks(networksFunc, rule.Value); err == nil {
					result = append(result, link.PingRule{Allow: allow, Table: table,
						Set: "GEOIP," + rule.Value, Networks: networks})
				} else if !allow {
					return append(result, link.PingRule{})
				}
			case rules.IPASN, rules.SourceIPCIDR, rules.ProcessName, rules.ProcessPath:
				if !allow && rule.Port == 0 {
					return append(result, link.PingRule{})
				}
			}
		}
	}
	target := snapshot.Settings.DefaultTarget
	if !state.active[target] {
		target = config.TargetDirect
	}
	return append(result, link.PingRule{Allow: state.direct(target), Table: state.table(target)})
}

func lookupNetworks(networksFunc NetworksFunc, code string) ([]netip.Prefix, error) {
	if networksFunc == nil {
		return nil, errors.New("GeoIP database is not available")
	}
	return networksFunc(code)
}

func build(snapshot config.Config, links map[string]link.Status, options Options) *buildState {
	state := &buildState{config: snapshot, links: links, variants: map[string][]rules.Variant{},
		active:   map[string]bool{config.TargetDirect: true, config.TargetReject: true},
		warnings: []string{}, cache: map[string][]dnsUpstream{}, origins: []string{},
		probe: map[string]string{}, sources: map[string]int{}, claims: map[rules.Key]string{},
		shadowed: map[string]string{}, providers: map[string]ruleProvider{},
		capture: options.Capture, servers: options.System}
	settings := snapshot.Settings
	state.document = document{MixedPort: settings.MixedPort, AllowLan: true,
		BindAddress: settings.BindAddress, Mode: "rule", LogLevel: settings.LogLevel,
		IPv6: settings.IPv6, Controller: options.Socket, FindProcess: "off",
		Profile: map[string]bool{"store-selected": false}, Proxies: []map[string]any{},
		Groups: []proxyGroup{}, Rules: []string{}}
	if options.ProxyBind != "" {
		state.document.BindAddress = options.ProxyBind
	}
	if options.Capture {
		state.document.RoutingMark = link.CaptureMark
		state.attachTun()
	}
	state.buildProxies(options)
	state.buildGroups()
	state.buildProbe(options)
	state.buildInbounds()
	state.buildRules()
	if len(state.providers) != 0 {
		state.document.Providers = state.providers
	}
	for name, addresses := range options.Hosts {
		if state.document.Hosts == nil {
			state.document.Hosts = map[string]any{}
		}
		state.document.Hosts[name] = addresses
	}
	return state
}

func setCredentials(proxy map[string]any, username string, password string, secure bool,
	skip bool) {
	if username != "" {
		proxy["username"], proxy["password"] = username, password
	}
	if secure {
		proxy["tls"], proxy["skip-cert-verify"] = true, skip
	}
}

func routeLabel(route config.Route, index int) string {
	if route.ID != "" {
		return "'" + route.ID + "'"
	}
	return fmt.Sprintf("#%v", index+1)
}

func (state *buildState) addRules(origin string, lines ...string) {
	state.document.Rules = append(state.document.Rules, lines...)
	for range lines {
		state.origins = append(state.origins, origin)
	}
}

// NOTE: mihomo stops at the first matching rule: a route whose every condition an earlier route
// already has never gets a hit, Shadowed names that earlier route.
func (state *buildState) claim(origin string, parsed []rules.Rule, variants []rules.Variant) {
	owner, free := "", false
	for _, rule := range parsed {
		for _, key := range rule.Keys(variants) {
			first, found := state.claims[rules.Key{Condition: key.Condition}]
			if !found {
				first, found = state.claims[key]
			}
			if !found {
				state.claims[key], free = origin, true
			} else if first == origin {
				free = true
			} else {
				owner = cmp.Or(owner, first)
			}
		}
	}
	if owner != "" && !free {
		state.shadowed[origin] = owner
	}
}

func (state *buildState) warnf(format string, arguments ...any) {
	state.warnings = append(state.warnings, fmt.Sprintf(format, arguments...))
}

// NOTE: The TUN takes only the queries to the pushed resolver of the OpenVPN inbounds: a client
// or another Proximity that asks a server of its own gets a real answer, not a placeholder.
// Capture sends every DNS query of the host to the same address (DNAT, see link.Capture),
// because mihomo cannot tell the queries of the host from those of the clients.
func (state *buildState) attachTun() {
	state.document.Tun = &tunSection{Enable: true, Device: link.CaptureDevice, Stack: "gvisor",
		DNSHijack: []string{link.InboundDNS + ":53"}}
	state.document.Sniffer = &snifferSection{Enable: true, Sniff: map[string]sniffPorts{
		"HTTP": {Ports: []string{"80", "8080-8880"}}, "TLS": {Ports: []string{"443", "8443"}},
		"QUIC": {Ports: []string{"443", "8443"}}}}
}

func (state *buildState) buildInbounds() {
	for _, inbound := range state.config.Inbounds {
		target, match := inbound.Target(), "IN-NAME,"+inbound.ID
		if !inbound.Enabled {
			continue
		} else if problem := state.config.InboundProblem(inbound); problem != "" {
			state.warnf("inbound '%v' is skipped: %v", inbound.ID, problem)
			continue
		}
		if server := inbound.OpenVPN; server != nil {
			match = "SRC-IP-CIDR," + server.Network
			if state.document.Tun == nil {
				state.attachTun()
			}
		} else {
			state.document.Listeners = append(state.document.Listeners, state.makeListener(inbound))
		}
		if target == "" {
			continue
		}
		for _, variant := range state.variants[target] {
			state.addRules(InboundOrigin(inbound.ID), fmt.Sprintf("AND,((%v),(DST-PORT,%v)),%v",
				match, variant.Port, variant.Target))
		}
		state.addRules(InboundOrigin(inbound.ID), match+","+target)
	}
}

// NOTE: The tools of the UI test a name or an address through one chosen outbound: a local
// listener where every user is sent to one outbound by an IN-USER rule ahead of all routes.
// SOCKS5 UDP of mihomo carries no user, so a UDP packet is sent to its outbound by the local
// port it comes from: every outbound owns ProbeSourceSize ports from ProbeSource on.
func (state *buildState) buildProbe(options Options) {
	if options.ProbePort == 0 {
		return
	}
	result := listener{Name: ProbeListener, Type: "mixed", Port: options.ProbePort,
		Listen: listenLocal, UDP: options.ProbeSource != 0, Users: []listenerUser{}}
	targets := []string{config.TargetDirect}
	for _, outbound := range state.config.Outbounds {
		if state.active[outbound.ID] {
			targets = append(targets, outbound.ID)
		}
	}
	for index, target := range targets {
		user := probeUser + strconv.Itoa(index)
		state.probe[target] = user
		result.Users = append(result.Users, listenerUser{user, options.ProbeSecret})
		state.addRules("", fmt.Sprintf("AND,((IN-NAME,%v),(IN-USER,%v)),%v", ProbeListener, user,
			target))
		if options.ProbeSource != 0 {
			first := options.ProbeSource + index*ProbeSourceSize
			state.sources[target] = first
			state.addRules("", fmt.Sprintf("AND,((IN-NAME,%v),(NETWORK,UDP),(SRC-PORT,%v-%v)),%v",
				ProbeListener, first, first+ProbeSourceSize-1, target))
		}
	}
	state.addRules("", "IN-NAME,"+ProbeListener+","+config.TargetReject)
	state.document.Listeners = append(state.document.Listeners, result)
}

func (state *buildState) makeListener(inbound config.Inbound) listener {
	socks := inbound.Socks5
	result := listener{Name: inbound.ID, Type: "socks", Port: inbound.Port, Listen: socks.Listen,
		UDP: socks.UDP, Users: []listenerUser{}}
	if socks.Listen == config.ListenAny && state.config.Settings.IPv6 {
		result.Listen = listenDual
	} else if socks.Listen == config.ListenAny {
		result.Listen = listenAll
	}
	for _, user := range inbound.ActiveUsers() {
		if !inbound.Anonymous {
			result.Users = append(result.Users, listenerUser{user.Name, user.Password})
		}
	}
	if socks.TLS {
		result.Certificate, result.PrivateKey = socks.Certificate, socks.Key
	}
	return result
}

// NOTE: A static site is the local web server of the static sites, reached as an HTTP proxy:
// its user tells the server which site answers a name of no site (see sites.Server).
func (state *buildState) buildProxies(options Options) {
	for _, outbound := range state.config.Outbounds {
		if !outbound.Enabled {
			continue
		}
		state.active[outbound.ID] = true
		proxy := map[string]any{"name": outbound.ID}
		switch outbound.Type {
		case config.TypeHost:
			proxy["type"], proxy["udp"] = "direct", true
			if host := outbound.Host; host.Mode == config.HostInterface && host.Gateway != "" {
				proxy["routing-mark"] = link.Table(outbound.Slot)
			} else if host.Mode == config.HostInterface {
				proxy["interface-name"] = host.Interface
			}
		case config.TypeSocks5:
			options := outbound.Socks5
			proxy["type"], proxy["server"], proxy["port"] = "socks5", options.Server, options.Port
			proxy["udp"] = options.UDP
			setCredentials(proxy, options.Username, options.Password, options.TLS,
				options.SkipCertVerify)
		case config.TypeHTTP:
			options := outbound.HTTP
			proxy["type"], proxy["server"], proxy["port"] = "http", options.Server, options.Port
			setCredentials(proxy, options.Username, options.Password, options.TLS,
				options.SkipCertVerify)
			state.buildSplit(outbound, proxy)
		case config.TypeHysteria2:
			buildHysteria2(outbound.Hysteria2, proxy)
		case config.TypeSSH:
			buildSSH(outbound.SSH, proxy)
		case config.TypeWireGuard:
			buildWireGuard(outbound.WireGuard, proxy)
		default:
			proxy["type"], proxy["udp"] = "direct", true
			proxy["routing-mark"] = link.Table(outbound.Slot)
		}
		state.document.Proxies = append(state.document.Proxies, proxy)
	}
	for _, static := range state.config.Statics {
		if !static.Enabled {
			continue
		}
		state.active[static.ID] = true
		proxy := map[string]any{"name": static.ID, "type": "http", "server": listenLocal,
			"port": options.StaticPort}
		setCredentials(proxy, static.ID, options.StaticSecret, false, false)
		state.document.Proxies = append(state.document.Proxies, proxy)
	}
}

// NOTE: Without up and down mihomo uses BBR; with them, the Brutal congestion control of
// Hysteria2 at those speeds. ports (port hopping) overrides port.
func buildHysteria2(options *config.Hysteria2Options, proxy map[string]any) {
	proxy["type"], proxy["server"], proxy["port"] = "hysteria2", options.Server, options.Port
	proxy["password"], proxy["udp"], proxy["alpn"] = options.Password, true, []string{"h3"}
	if options.Ports != "" {
		proxy["ports"] = options.Ports
	}
	if options.Ports != "" && options.HopInterval != 0 {
		proxy["hop-interval"] = options.HopInterval
	}
	if options.Up != 0 {
		proxy["up"] = fmt.Sprintf("%v Mbps", options.Up)
	}
	if options.Down != 0 {
		proxy["down"] = fmt.Sprintf("%v Mbps", options.Down)
	}
	if options.Obfs != "" {
		proxy["obfs"], proxy["obfs-password"] = options.Obfs, options.ObfsPassword
	}
	if options.SNI != "" {
		proxy["sni"] = options.SNI
	}
	if options.SkipCertVerify {
		proxy["skip-cert-verify"] = true
	}
}

// NOTE: SSH carries TCP only (direct-tcpip channels): mihomo has no UDP for it.
func buildSSH(options *config.SSHOptions, proxy map[string]any) {
	proxy["type"], proxy["server"], proxy["port"] = "ssh", options.Server, options.Port
	proxy["username"] = options.Username
	if options.Password != "" {
		proxy["password"] = options.Password
	}
	if options.PrivateKey != "" {
		proxy["private-key"] = options.PrivateKey
	}
	if options.PrivateKeyPassphrase != "" {
		proxy["private-key-passphrase"] = options.PrivateKeyPassphrase
	}
	if keys := options.HostKeys(); len(keys) != 0 {
		proxy["host-key"] = keys
	}
}

// NOTE: One peer goes in plain keys and gets 0.0.0.0/0 and ::/0 by the addresses of the
// interface: mihomo applies allowed-ips only to a list of peers, used for two and more. The
// configuration is checked when it is saved or loaded.
func buildWireGuard(options *config.WireGuardOptions, proxy map[string]any) {
	setup, _ := options.Setup()
	proxy["type"], proxy["udp"], proxy["private-key"] = "wireguard", true, setup.PrivateKey
	if setup.IP != "" {
		proxy["ip"] = setup.IP
	}
	if setup.IPv6 != "" {
		proxy["ipv6"] = setup.IPv6
	}
	if setup.MTU != 0 {
		proxy["mtu"] = setup.MTU
	}
	if setup.Keepalive != 0 {
		proxy["persistent-keepalive"] = setup.Keepalive
	}
	peers := []map[string]any{}
	for _, peer := range setup.Peers {
		item := map[string]any{"server": peer.Server, "port": peer.Port,
			"public-key": peer.PublicKey}
		if peer.PresharedKey != "" {
			item["pre-shared-key"] = peer.PresharedKey
		}
		if len(peer.AllowedIPs) != 0 {
			item["allowed-ips"] = peer.AllowedIPs
		}
		peers = append(peers, item)
	}
	if len(peers) == 1 {
		maps.Copy(proxy, peers[0])
	} else {
		proxy["peers"] = peers
	}
}

func (state *buildState) buildSplit(outbound config.Outbound, proxy map[string]any) {
	options := outbound.HTTP
	if options.Single {
		return
	}
	for _, item := range []struct {
		server string
		port   int
		suffix string
		match  int
	}{{options.HTTPSServer, options.HTTPSPort, secureSuffix, securePort},
		{options.FTPServer, options.FTPPort, fileSuffix, filePort}} {
		if item.server == "" {
			continue
		}
		variant := map[string]any{}
		for key, value := range proxy {
			variant[key] = value
		}
		variant["name"], variant["server"] = outbound.ID+item.suffix, item.server
		variant["port"] = item.port
		state.document.Proxies = append(state.document.Proxies, variant)
		state.variants[outbound.ID] = append(state.variants[outbound.ID],
			rules.Variant{Port: item.match, Target: outbound.ID + item.suffix})
	}
}

func (state *buildState) buildGroups() {
	for _, fallback := range state.config.Fallbacks {
		members := []string{}
		for _, id := range fallback.Outbounds {
			if state.active[id] {
				members = append(members, id)
			}
		}
		if !fallback.Enabled {
			continue
		} else if len(members) == 0 {
			state.warnf("fallback '%v' is skipped: no enabled outbounds", fallback.ID)
			continue
		}
		state.active[fallback.ID] = true
		state.appendGroup(fallback, fallback.ID, members)
		for _, item := range []struct {
			suffix string
			port   int
		}{{secureSuffix, securePort}, {fileSuffix, filePort}} {
			mapped, found := []string{}, false
			for _, id := range members {
				name := id
				for _, variant := range state.variants[id] {
					if variant.Port == item.port {
						name, found = variant.Target, true
					}
				}
				mapped = append(mapped, name)
			}
			if found {
				state.appendGroup(fallback, fallback.ID+item.suffix, mapped)
				state.variants[fallback.ID] = append(state.variants[fallback.ID],
					rules.Variant{Port: item.port, Target: fallback.ID + item.suffix})
			}
		}
	}
}

func (state *buildState) appendGroup(fallback config.Fallback, name string, members []string) {
	group := proxyGroup{Name: name, Type: "fallback", Proxies: members, URL: fallback.URL,
		Interval: fallback.Interval, Timeout: healthTimeout}
	if !fallback.HealthCheck {
		group = proxyGroup{Name: name, Type: "select", Proxies: state.alive(members)}
	}
	state.document.Groups = append(state.document.Groups, group)
}

func (state *buildState) alive(members []string) []string {
	result := []string{}
	for _, name := range members {
		if status, found := state.links[Owner(name)]; !found || status.State == link.StateUp {
			result = append(result, name)
		}
	}
	if len(result) == 0 {
		return members
	}
	return result
}

func (state *buildState) direct(target string) bool {
	if target == config.TargetDirect {
		return true
	}
	for _, outbound := range state.config.Outbounds {
		if outbound.ID == target {
			return outbound.Type == config.TypeHost
		}
	}
	for _, group := range state.document.Groups {
		if group.Name == target {
			return !slices.ContainsFunc(group.Proxies, func(member string) bool {
				return !state.direct(member)
			})
		}
	}
	return false
}

func (state *buildState) table(target string) int {
	for _, outbound := range state.config.Outbounds {
		if outbound.ID == target && outbound.IsTunnel() {
			return link.Table(outbound.Slot)
		}
	}
	return 0
}

func (state *buildState) buildRules() {
	for index, route := range state.config.Routes {
		label := routeLabel(route, index)
		if !route.Enabled {
			continue
		} else if !state.active[route.Target] {
			state.warnf("route %v is skipped: target '%v' is disabled or does not exist", label,
				route.Target)
			continue
		}
		parsed, err := rules.Parse(route.Directive, route.Params)
		if err != nil {
			state.warnf("route %v is skipped: %v", label, err)
			continue
		}
		state.noteDomains(route.Target, parsed)
		state.claim(route.Key, parsed, state.variants[route.Target])
		for _, rule := range parsed {
			state.addRules(route.Key, rule.Lines(route.Target, state.variants[route.Target])...)
			if strings.HasPrefix(rule.Directive, "PROCESS-") {
				state.document.FindProcess = "strict"
			}
		}
	}
	target := state.config.Settings.DefaultTarget
	if !state.active[target] {
		state.warnf("default target '%v' is disabled, using '%v'", target, config.TargetDirect)
		target = config.TargetDirect
	}
	state.addRules(OriginDefault, "MATCH,"+target)
	state.buildDNS(target)
}
