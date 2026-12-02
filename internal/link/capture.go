package link

import (
	"fmt"
	"hash/fnv"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"
)

type PingRule struct {
	Prefix   netip.Prefix
	Allow    bool
	Table    int
	Set      string
	Networks []netip.Prefix
}

type captureState struct {
	device string
	active bool
	ipv6   bool
	index  int
	ping   string
}

type pingFamily struct {
	six      bool
	protocol string
	match    string
	number   string
	ip       string
	source   string
	fake     string
	resolver string
}

const CaptureDevice = devicePrefix + "tun"
const CaptureMark = tableBase
const CaptureFakeIPRange = "198.18.0.1/16"
const captureSource = "198.18.0.0/30"
const captureSource6 = "fdfe:dcba:9876::/126"
const bypassPriority = "5150"
const dnsPriority = "5155"
const localPriority = "5160"
const pingPriority = "5165"
const pingDefaultPriority = "5166"
const capturePriority = "5170"
const maxPingRules = 4096

// iproute2 6.1 (the container image) accepts only numeric protocols in `ip rule`.
const dnsUDP = "17"
const dnsTCP = "6"
const pingChain = "PROXIMITY-PING"
const markChain = "PROXIMITY-PING-MARK"
const natChain = "PROXIMITY-PING-NAT"
const pingSetPrefix = "proximity-ping"
const pingSetSize = 65536
const dnsChain = "PROXIMITY-DNS"

var pingFamilies = []pingFamily{{false, "icmp", "--icmp-type", "1", "-4", captureSource,
	"198.18.0.0/16", InboundDNS + ":53"}, {true, "ipv6-icmp", "--icmpv6-type", "58", "-6",
	captureSource6, "", "[fdfe:dcba:9876::2]:53"}}
var tunnelDevices = []string{devicePrefix + "o+", devicePrefix + "a+"}

// NOTE: mihomo answers an echo request that came into the TUN with its own request sent
// directly, past the rules; ping lists the addresses where such a request may go out.
func (manager *Manager) Capture(enabled bool, ipv6 bool, ping []PingRule) bool {
	manager.mutex.Lock()
	defer manager.mutex.Unlock()
	if enabled = enabled && manager.options.HostNetwork; !enabled {
		ping = nil
	}
	manager.capture.filter(manager.options.Tools, ping, ipv6)
	return manager.capture.ensure(manager.options.Tools, enabled, ipv6)
}

func (capture *captureState) ensure(tools Tools, enabled bool, ipv6 bool) bool {
	if !enabled {
		if capture.active {
			capture.remove(tools)
		}
		return false
	} else if !capture.active || capture.ipv6 != ipv6 {
		capture.remove(tools)
		capture.install(tools, ipv6)
	}
	device, err := net.InterfaceByName(capture.device)
	if err != nil {
		capture.index = 0
		return false
	} else if device.Index == capture.index {
		return true
	}
	table := strconv.Itoa(CaptureMark)
	if _, err = tools.ip("-4", "route", "replace", "default", "dev", capture.device, "table",
		table); err != nil {
		return false
	}
	if capture.index = device.Index; ipv6 {
		_, _ = tools.ip("-6", "route", "replace", "default", "dev", capture.device, "table", table)
	}
	return true
}

func (capture *captureState) install(tools Tools, ipv6 bool) {
	table := strconv.Itoa(CaptureMark)
	families := map[string][]string{"-4": {"0.0.0.0/32", captureSource}}
	if ipv6 {
		families["-6"] = []string{"::/128", captureSource6}
	}
	for family, sources := range families {
		_, _ = tools.ip(family, "rule", "add", "priority", bypassPriority, "fwmark", table, "lookup",
			"main")
		_, _ = tools.ip(family, "rule", "add", "priority", localPriority, "lookup", "main",
			"suppress_prefixlength", "0")
		for _, source := range sources {
			// NOTE: Without "from" the strict reverse path filter (rp_filter=1) finds this rule
			// for an answer of a DNS server to the router itself and drops the answer.
			for _, protocol := range []string{dnsUDP, dnsTCP} {
				_, _ = tools.ip(family, "rule", "add", "priority", dnsPriority, "from", source, "iif",
					"lo", "ipproto", protocol, "dport", "53", "lookup", table)
			}
			_, _ = tools.ip(family, "rule", "add", "priority", capturePriority, "from", source, "iif",
				"lo", "lookup", table)
		}
	}
	for _, family := range pingFamilies {
		if !family.six || ipv6 {
			family.redirect(tools)
		}
	}
	capture.active, capture.ipv6, capture.index = true, ipv6, 0
}

func (capture *captureState) remove(tools Tools) {
	for _, family := range []string{"-4", "-6"} {
		for _, priority := range []string{bypassPriority, dnsPriority, localPriority, capturePriority} {
			for range 8 {
				if _, err := tools.ip(family, "rule", "del", "priority", priority); err != nil {
					break
				}
			}
		}
		_, _ = tools.ip(family, "route", "flush", "table", strconv.Itoa(CaptureMark))
	}
	for _, family := range pingFamilies {
		family.unredirect(tools)
	}
	capture.active, capture.index = false, 0
}

// NOTE: Ping of a tunnel route does not enter the TUN: an `ip rule` sends it into the table
// of the outbound and its source, the address of the TUN that ping chose, is masqueraded.
// The rules keep the order of the routes, so an earlier route to the TUN still wins. The
// rule of the default target has its own priority: the kernel takes a rule without "to"
// for a copy of a rule with the same table and "to".
func (capture *captureState) filter(tools Tools, ping []PingRule, ipv6 bool) {
	signature := pingSignature(ping, ipv6)
	if signature == capture.ping {
		return
	}
	capture.removePing(tools)
	if capture.ping = signature; ping == nil {
		return
	}
	last := -1
	for index, rule := range ping {
		if rule.Table != 0 {
			last = index
		}
	}
	for _, family := range pingFamilies {
		binary := family.binary(tools)
		if family.six && !ipv6 {
			continue
		} else if _, err := tools.firewallOf(binary, "-N", pingChain); err != nil {
			continue
		}
		marks, tunnel := [][]string{}, 0
		for index, rule := range ping {
			arguments, verdict := []string{"-A", pingChain}, "DROP"
			if !family.owns(rule) {
				continue
			} else if rule.Allow {
				verdict = "RETURN"
			}
			match, err := family.destination(tools, index, rule)
			if err != nil && rule.Allow {
				continue
			}
			_, _ = tools.firewallOf(binary, append(append(arguments, match...), "-j", verdict)...)
			if err != nil {
				// NOTE: Without the set the addresses of the rule cannot be checked, so every
				// later address is dropped.
				break
			} else if rule.Set != "" && rule.Table != 0 {
				marks = append(marks, append(slices.Clone(match), "-j", "MARK", "--set-mark",
					strconv.Itoa(rule.Table)))
				tunnel = len(marks) + 1
			}
			marks = append(marks, append(slices.Clone(match), "-j", "RETURN"))
		}
		_, _ = tools.firewallOf(binary, append([]string{"-I", "OUTPUT", "1"}, family.jump()...)...)
		family.mark(tools, marks[:tunnel])
		if last < 0 {
			continue
		}
		for _, rule := range ping[:last+1] {
			family.route(tools, rule)
		}
		for _, device := range tunnelDevices {
			_, _ = tools.firewallOf(binary, append([]string{"-A", "POSTROUTING"},
				family.masquerade(device)...)...)
		}
	}
}

func (capture *captureState) removePing(tools Tools) {
	for _, family := range pingFamilies {
		binary := family.binary(tools)
		for range 4 {
			if _, err := tools.firewallOf(binary, append([]string{"-D", "OUTPUT"},
				family.jump()...)...); err != nil {
				break
			}
		}
		_, _ = tools.firewallOf(binary, "-F", pingChain)
		_, _ = tools.firewallOf(binary, "-X", pingChain)
		family.unmark(tools)
		if output, err := tools.ipset("", "list", "-n"); err == nil {
			for _, name := range strings.Fields(output) {
				if strings.HasPrefix(name, pingSetPrefix+family.ip[1:]+"-") {
					_, _ = tools.ipset("", "destroy", name)
				}
			}
		}
		for _, device := range tunnelDevices {
			for range 4 {
				if _, err := tools.firewallOf(binary, append([]string{"-D", "POSTROUTING"},
					family.masquerade(device)...)...); err != nil {
					break
				}
			}
		}
		for _, priority := range []string{pingPriority, pingDefaultPriority} {
			for range maxPingRules {
				if _, err := tools.ip(family.ip, "rule", "del", "priority", priority); err != nil {
					break
				}
			}
		}
	}
}

// NOTE: An `ip rule` cannot match a set, so ping of a GEOIP route to a tunnel gets the mark of
// the table of the outbound in `mangle`, and the kernel routes it again by the rule `fwmark`
// of that table. Earlier routes return first and keep their order. The source of such ping
// is the address of another device, so it is masqueraded.
func (family pingFamily) mark(tools Tools, rules [][]string) {
	binary, tables := family.binary(tools), []string{}
	if len(rules) == 0 {
		return
	} else if _, err := tools.firewallOf(binary, "-t", "mangle", "-N", markChain); err != nil {
		return
	}
	for _, rule := range rules {
		_, _ = tools.firewallOf(binary, append([]string{"-t", "mangle", "-A", markChain},
			rule...)...)
		if index := slices.Index(rule, "--set-mark"); index >= 0 &&
			!slices.Contains(tables, rule[index+1]) {
			tables = append(tables, rule[index+1])
		}
	}
	_, _ = tools.firewallOf(binary, append([]string{"-t", "mangle", "-I", "OUTPUT", "1"},
		family.markJump()...)...)
	if _, err := tools.firewallOf(binary, "-t", "nat", "-N", natChain); err != nil {
		return
	}
	for _, table := range tables {
		_, _ = tools.firewallOf(binary, "-t", "nat", "-A", natChain, "-m", "mark", "--mark", table,
			"-p", family.protocol, "-j", "MASQUERADE")
	}
	_, _ = tools.firewallOf(binary, "-t", "nat", "-A", "POSTROUTING", "-j", natChain)
}

func (family pingFamily) unmark(tools Tools) {
	binary := family.binary(tools)
	for range 4 {
		if _, err := tools.firewallOf(binary, append([]string{"-t", "mangle", "-D", "OUTPUT"},
			family.markJump()...)...); err != nil {
			break
		}
	}
	_, _ = tools.firewallOf(binary, "-t", "mangle", "-F", markChain)
	_, _ = tools.firewallOf(binary, "-t", "mangle", "-X", markChain)
	for range 4 {
		if _, err := tools.firewallOf(binary, "-t", "nat", "-D", "POSTROUTING", "-j",
			natChain); err != nil {
			break
		}
	}
	_, _ = tools.firewallOf(binary, "-t", "nat", "-F", natChain)
	_, _ = tools.firewallOf(binary, "-t", "nat", "-X", natChain)
}

func (family pingFamily) binary(tools Tools) string {
	if family.six {
		return tools.Ip6tables
	}
	return tools.Iptables
}

// NOTE: The TUN hijacks only the queries to the resolver of the OpenVPN inbounds, so the
// clients of an inbound reach their own DNS servers. A captured query of the host (its source
// is the address of the TUN) goes to that resolver, mihomo answers it with fake-IP as before.
func (family pingFamily) redirect(tools Tools) {
	binary := family.binary(tools)
	if _, err := tools.firewallOf(binary, "-t", "nat", "-N", dnsChain); err != nil {
		return
	}
	for _, protocol := range []string{"udp", "tcp"} {
		_, _ = tools.firewallOf(binary, "-t", "nat", "-A", dnsChain, "-s", family.source, "-p",
			protocol, "--dport", "53", "-j", "DNAT", "--to-destination", family.resolver)
	}
	_, _ = tools.firewallOf(binary, "-t", "nat", "-I", "OUTPUT", "1", "-j", dnsChain)
}

func (family pingFamily) unredirect(tools Tools) {
	binary := family.binary(tools)
	for range 4 {
		if _, err := tools.firewallOf(binary, "-t", "nat", "-D", "OUTPUT", "-j",
			dnsChain); err != nil {
			break
		}
	}
	_, _ = tools.firewallOf(binary, "-t", "nat", "-F", dnsChain)
	_, _ = tools.firewallOf(binary, "-t", "nat", "-X", dnsChain)
}

func (family pingFamily) jump() []string {
	return []string{"-m", "mark", "--mark", strconv.Itoa(CaptureMark), "-p", family.protocol,
		family.match, "echo-request", "-j", pingChain}
}

func (family pingFamily) markJump() []string {
	return []string{"-m", "mark", "--mark", "0", "-p", family.protocol, family.match,
		"echo-request", "-j", markChain}
}

func (family pingFamily) masquerade(device string) []string {
	return []string{"-t", "nat", "-s", family.source, "-o", device, "-p", family.protocol, "-j",
		"MASQUERADE"}
}

func (family pingFamily) owns(rule PingRule) bool {
	return !rule.Prefix.IsValid() || rule.Prefix.Addr().Is6() == family.six
}

// NOTE: A country has thousands of networks, so they go into one ipset with one restore.
func (family pingFamily) destination(tools Tools, index int, rule PingRule) ([]string, error) {
	if rule.Prefix.IsValid() {
		return []string{"-d", rule.Prefix.String()}, nil
	} else if rule.Set == "" {
		return []string{}, nil
	}
	name, kind, lines := pingSetPrefix+family.ip[1:]+"-"+strconv.Itoa(index), "inet", []string{}
	if family.six {
		kind = "inet6"
	}
	for _, network := range rule.Networks {
		if network.Addr().Is6() == family.six {
			lines = append(lines, "add "+name+" "+network.String())
		}
	}
	lines = append([]string{fmt.Sprintf("create %v hash:net family %v maxelem %v", name, kind,
		max(pingSetSize, len(lines)))}, lines...)
	if _, err := tools.ipset(strings.Join(lines, "\n")+"\n", "restore", "-exist"); err != nil {
		return nil, fmt.Errorf("failed to create set '%v' of '%v': %w", name, rule.Set, err)
	}
	return []string{"-m", "set", "--match-set", name, "dst"}, nil
}

func (family pingFamily) route(tools Tools, rule PingRule) {
	table, priority, rest := strconv.Itoa(CaptureMark), pingPriority, []string{}
	if !family.owns(rule) || rule.Set != "" {
		return
	} else if rule.Table != 0 {
		table = strconv.Itoa(rule.Table)
	}
	if rule.Prefix.IsValid() {
		rest = []string{"to", rule.Prefix.String()}
	} else if priority = pingDefaultPriority; family.fake != "" {
		_, _ = tools.ip(family.ip, "rule", "add", "priority", pingPriority, "ipproto",
			family.number, "to", family.fake, "lookup", strconv.Itoa(CaptureMark))
	}
	_, _ = tools.ip(append(append([]string{family.ip, "rule", "add", "priority", priority,
		"ipproto", family.number}, rest...), "lookup", table)...)
}

func (rule PingRule) Matches(address netip.Addr) bool {
	if rule.Set != "" {
		return slices.ContainsFunc(rule.Networks, func(network netip.Prefix) bool {
			return network.Contains(address)
		})
	}
	return !rule.Prefix.IsValid() || rule.Prefix.Contains(address)
}

func pingSignature(ping []PingRule, ipv6 bool) string {
	result := fmt.Sprint(ping != nil, ipv6)
	for _, rule := range ping {
		hash := fnv.New64a()
		for _, network := range rule.Networks {
			data, _ := network.MarshalBinary()
			_, _ = hash.Write(data)
		}
		result += fmt.Sprintf(" %v/%v/%v/%v/%x", rule.Prefix, rule.Allow, rule.Table, rule.Set,
			hash.Sum64())
	}
	return result
}
