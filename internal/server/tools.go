package server

import (
	"bufio"
	"cmp"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"proximity/internal/config"
	"proximity/internal/link"
	"proximity/internal/router"
	"proximity/internal/tools"
)

type probeState struct {
	port    int
	secret  string
	waiters map[int]chan string
}

type trialResult struct {
	rule    string
	chain   []string
	elapsed time.Duration
	proxied bool
	err     error
}

type toolRequest struct {
	Host  string `json:"host"`
	Port  int    `json:"port"`
	Count int    `json:"count"`
}

type timingRequest struct {
	URL   string `json:"url"`
	Count int    `json:"count"`
}

type stageTiming struct {
	Connect   float64 `json:"connect"`
	Dialed    bool    `json:"dialed"`
	TLS       float64 `json:"tls"`
	Wait      float64 `json:"wait"`
	Transfer  float64 `json:"transfer"`
	Total     float64 `json:"total"`
	Status    int     `json:"status"`
	Size      int64   `json:"size"`
	Untrusted string  `json:"untrusted"`
	Error     string  `json:"error"`
}

type routeTiming struct {
	Rule   string        `json:"rule"`
	Key    string        `json:"key"`
	Name   string        `json:"name"`
	Target string        `json:"target"`
	Chain  []string      `json:"chain"`
	Runs   []stageTiming `json:"runs"`
}

type pathTiming struct {
	ID    string        `json:"id"`
	Type  string        `json:"type"`
	State string        `json:"state"`
	Runs  []stageTiming `json:"runs"`
	Error string        `json:"error"`
}

type timingResult struct {
	URL       string       `json:"url"`
	Host      string       `json:"host"`
	Count     int          `json:"count"`
	Addresses []string     `json:"addresses"`
	DNS       float64      `json:"dns"`
	Problem   string       `json:"problem"`
	Route     routeTiming  `json:"route"`
	Outbounds []pathTiming `json:"outbounds"`
}

type routeCheck struct {
	Rule    string   `json:"rule"`
	Key     string   `json:"key"`
	Name    string   `json:"name"`
	Target  string   `json:"target"`
	Chain   []string `json:"chain"`
	Latency float64  `json:"latency"`
	Proxied bool     `json:"proxied"`
	Error   string   `json:"error"`
}

type resolverCheck struct {
	Server    string   `json:"server"`
	Addresses []string `json:"addresses"`
	Latency   float64  `json:"latency"`
	Error     string   `json:"error"`
}

type connectCheck struct {
	Latency float64 `json:"latency"`
	Proxied bool    `json:"proxied"`
	Error   string  `json:"error"`
}

type outboundCheck struct {
	ID        string          `json:"id"`
	Type      string          `json:"type"`
	State     string          `json:"state"`
	Resolvers []resolverCheck `json:"resolvers"`
	Connect   connectCheck    `json:"connect"`
	QUIC      *connectCheck   `json:"quic"`
}

type lookupResult struct {
	Host      string          `json:"host"`
	Port      int             `json:"port"`
	Route     routeCheck      `json:"route"`
	Addresses []string        `json:"addresses"`
	Problem   string          `json:"problem"`
	Outbounds []outboundCheck `json:"outbounds"`
}

type pingCheck struct {
	ID      string        `json:"id"`
	Type    string        `json:"type"`
	State   string        `json:"state"`
	Method  string        `json:"method"`
	Path    link.Path     `json:"path"`
	Sent    int           `json:"sent"`
	Replies []tools.Reply `json:"replies"`
	Error   string        `json:"error"`
}

type pingResult struct {
	Host      string      `json:"host"`
	Address   string      `json:"address"`
	Port      int         `json:"port"`
	Count     int         `json:"count"`
	System    string      `json:"system"`
	Blocked   bool        `json:"blocked"`
	Capture   bool        `json:"capture"`
	Fake      bool        `json:"fake"`
	Outbounds []pingCheck `json:"outbounds"`
}

const probeTimeout = 8 * time.Second
const probeSourceBase = 61000
const quicTimeout = 4 * time.Second
const quicPort = "443"
const connectionPoll = 200 * time.Millisecond
const lateLine = 500 * time.Millisecond
const proxySettle = 5 * time.Second
const pingInterval = 200 * time.Millisecond
const defaultToolPort = 443
const defaultPingCount = 5
const maxPingCount = 20
const timingTimeout = 15 * time.Second
const timingPoll = 20 * time.Millisecond
const defaultTimingCount = 3
const maxTimingCount = 10
const methodICMP = "icmp"
const methodTCP = "tcp"
const systemResolver = "system"
const hostCheckInterval = 30 * time.Second
const hostCheckTimeout = 5 * time.Second
const dnsPort = "53"
const defaultName = "Everything else"

var schemePorts = map[string]int{"http": 80, "https": 443, "ftp": 21, "ssh": 22}
var webSchemes = []string{"http", "https"}
var sourcePattern = regexp.MustCompile(`127\.0\.0\.1:(\d+)(?:\([^)]*\))? --> `)
var matchPattern = regexp.MustCompile(
	` --> \S+ (?:match (.+?) |doesn't match any rule )?using (.+)$`)
var failurePattern = regexp.MustCompile(`^\[TCP\] dial (.+?)(?: \(match (.*?)\))? \S+ --> \S+ ` +
	`error: (.*?)"?$`)

func makeProbe() (int, string, error) {
	buffer := make([]byte, 16)
	if _, err := rand.Read(buffer); err != nil {
		return 0, "", fmt.Errorf("failed to read random data: %w", err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, "", fmt.Errorf("failed to find free port: %w", err)
	}
	defer listener.Close()
	return listener.Addr().(*net.TCPAddr).Port, hex.EncodeToString(buffer), nil
}

func parseChain(text string) []string {
	result := []string{}
	for _, name := range strings.FieldsFunc(text, func(symbol rune) bool {
		return symbol == '[' || symbol == ']'
	}) {
		if name = strings.TrimSpace(name); name != "" {
			result = append(result, name)
		}
	}
	return result
}

func milliseconds(duration time.Duration) float64 {
	return float64(duration.Microseconds()) / 1000
}

// NOTE: The way an echo request of a client takes while the host is captured: the first
// ping rule of the routes that covers the address (see router.Ping).
func systemPing(snapshot config.Config, links map[string]link.Status, address netip.Addr,
	networksFunc router.NetworksFunc) (string, bool) {
	for _, rule := range router.Ping(snapshot, links, networksFunc) {
		if !rule.Matches(address) {
			continue
		} else if rule.Allow {
			return config.TargetDirect, false
		}
		for _, outbound := range snapshot.Outbounds {
			if link.Table(outbound.Slot) == rule.Table && rule.Table != 0 {
				return outbound.ID, false
			}
		}
		return "", true
	}
	return config.TargetDirect, false
}

func lastOutputLine(output string) string {
	lines := slices.DeleteFunc(strings.Split(strings.TrimSpace(output), "\n"),
		func(line string) bool { return strings.TrimSpace(line) == "" })
	if len(lines) == 0 {
		return ""
	}
	return strings.TrimSpace(lines[len(lines)-1])
}

func parseTrial(line string, elapsed time.Duration) trialResult {
	result := trialResult{chain: []string{}, elapsed: elapsed}
	if match := failurePattern.FindStringSubmatch(line); match != nil {
		result.rule, result.chain, result.err = readableRule(match[2]), parseChain(match[1]),
			errors.New(match[3])
	} else if match := matchPattern.FindStringSubmatch(line); match != nil {
		result.rule, result.chain = cmp.Or(match[1], "Match"), parseChain(match[2])
	}
	return result
}

func connectionRule(connection router.Connection) (string, []string) {
	rule, chain := connection.Rule, slices.Clone(connection.Chains)
	if connection.Payload != "" {
		rule += "(" + connection.Payload + ")"
	}
	slices.Reverse(chain)
	return rule, chain
}

// NOTE: The router answers CONNECT at once and dials the target after it; dial is when its
// connection to the target was ready. The handshake of TLS waits for the dial, so its stage
// starts there. Without dial the connection is part of the next stage.
func splitStages(marks tools.Marks, dial time.Duration) stageTiming {
	result := stageTiming{Dialed: dial > 0}
	dial = min(max(dial, 0), marks.FirstByte)
	secured := max(marks.Handshake, dial)
	result.Connect, result.TLS = milliseconds(dial), milliseconds(secured-dial)
	result.Wait = milliseconds(marks.FirstByte - secured)
	result.Transfer = milliseconds(marks.Done - marks.FirstByte)
	result.Total, result.Status, result.Size = milliseconds(marks.Done), marks.Status, marks.Size
	result.Untrusted = marks.Untrusted
	return result
}

// NOTE: A failed dial names its rule as "Type/payload"; shown like a success, "Type(payload)".
func readableRule(text string) string {
	if kind, payload, found := strings.Cut(text, "/"); found && payload != "" {
		return kind + "(" + payload + ")"
	} else if found {
		return kind
	}
	return text
}

func settleProxy(outbound config.Outbound, wait time.Duration) func([]string) time.Duration {
	return func([]string) time.Duration {
		if outbound.Type == config.TypeSocks5 || outbound.Type == config.TypeHTTP {
			return wait
		}
		return 0
	}
}

func (request *toolRequest) normalize() error {
	host, port := strings.TrimSpace(request.Host), 0
	if strings.Contains(host, "://") {
		address, err := url.Parse(host)
		if err != nil {
			return fail(http.StatusBadRequest, "cannot parse %q as address: %v", host, err)
		}
		host, port = address.Host, schemePorts[strings.ToLower(address.Scheme)]
	}
	if name, text, err := net.SplitHostPort(host); err == nil {
		host, port = name, 0
		if number, err := strconv.Atoi(text); err == nil {
			port = number
		}
	}
	if request.Host = strings.Trim(host, "[]"); request.Host == "" {
		return fail(http.StatusBadRequest, "host does not exist")
	} else if strings.ContainsAny(request.Host, " /\\@") {
		return fail(http.StatusBadRequest, "invalid host '%v'", request.Host)
	}
	request.Port = cmp.Or(request.Port, port, defaultToolPort)
	request.Count = min(max(cmp.Or(request.Count, defaultPingCount), 1), maxPingCount)
	if request.Port < 1 || request.Port > 65535 {
		return fail(http.StatusBadRequest, "invalid port (%v)", request.Port)
	}
	return nil
}

func (request *timingRequest) normalize() (*url.URL, error) {
	text := strings.TrimSpace(request.URL)
	if !strings.Contains(text, "://") {
		text = "https://" + text
	}
	address, err := url.Parse(text)
	if err != nil {
		return nil, fail(http.StatusBadRequest, "cannot parse %q as address: %v", request.URL, err)
	} else if address.Scheme = strings.ToLower(address.Scheme); !slices.Contains(webSchemes,
		address.Scheme) {
		return nil, fail(http.StatusBadRequest, "unexpected scheme '%v'", address.Scheme)
	} else if address.Hostname() == "" {
		return nil, fail(http.StatusBadRequest, "host does not exist")
	}
	address.Path, address.Fragment, address.User = cmp.Or(address.Path, "/"), "", nil
	request.Count = min(max(cmp.Or(request.Count, defaultTimingCount), 1), maxTimingCount)
	return address, nil
}

func (server *Server) observe(line string) {
	server.tracker.Observe(line)
	match := sourcePattern.FindStringSubmatch(line)
	if match == nil {
		return
	}
	port, _ := strconv.Atoi(match[1])
	server.mutex.Lock()
	defer server.mutex.Unlock()
	if waiter, found := server.probe.waiters[port]; found {
		select {
		case waiter <- line:
		default:
		}
	}
}

// NOTE: A test connection asks the router to connect to the target and waits for its log line:
// mihomo answers CONNECT at once and dials afterwards, the line tells the rule, the chain and
// whether the dial succeeded. The log stream can lag behind a reload, so an open connection in
// /connections also counts. A proxy may accept before it reaches the target: on ports 80 and
// 443 a real request asks the target (the time runs until it answers), on other ports settle
// is how long to wait for the far side to close such a connection.
func (server *Server) trial(ctx context.Context, proxy string, user string, target string,
	settle func(chain []string) time.Duration) trialResult {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	result, dialer := trialResult{chain: []string{}}, net.Dialer{}
	connection, err := dialer.DialContext(ctx, "tcp", proxy)
	if err != nil {
		result.err = fmt.Errorf("failed to connect to router '%v': %w", proxy, err)
		return result
	}
	defer connection.Close()
	port, closed := connection.LocalAddr().(*net.TCPAddr).Port, make(chan struct{})
	waiter, forget := server.watchPort(port)
	defer forget()
	request := fmt.Sprintf("CONNECT %v HTTP/1.1\r\nHost: %v\r\n", target, target)
	if credentials := server.credentials(user); credentials != "" {
		request += "Proxy-Authorization: Basic " + credentials + "\r\n"
	}
	started := time.Now()
	if _, err = connection.Write([]byte(request + "\r\n")); err != nil {
		result.err = fmt.Errorf("failed to send request to router: %w", err)
		return result
	}
	reader, answered := bufio.NewReader(connection), make(chan struct{})
	var watched error
	go func() {
		defer close(closed)
		if response, err := http.ReadResponse(reader, nil); err != nil {
			watched = err
		} else if response.StatusCode != http.StatusOK {
			watched = fmt.Errorf("unexpected answer of router (%v)", response.StatusCode)
		} else {
			close(answered)
			_, watched = reader.Peek(1)
		}
	}()
	ticker := time.NewTicker(connectionPoll)
	defer ticker.Stop()
	for reported := false; !reported; {
		select {
		case line := <-waiter:
			result, reported = parseTrial(line, time.Since(started)), true
		case <-ticker.C:
			result, reported = server.findTrial(port, time.Since(started))
		case <-closed:
			select {
			case line := <-waiter:
				result = parseTrial(line, time.Since(started))
			case <-time.After(lateLine):
				result.err = errors.New("connection closed by the router")
			}
			return result
		case <-ctx.Done():
			result.err = errors.New("router did not report the connection")
			return result
		}
	}
	if wait := settle(result.chain); result.err != nil || wait == 0 {
		return result
	} else if !tools.Answers(target) {
		result.proxied = true
		select {
		case <-closed:
			result.err = errors.New("closed by the far side: the proxy could not reach the target")
		case <-time.After(wait):
		case <-ctx.Done():
		}
		return result
	}
	select {
	case <-answered:
	case <-closed:
	case <-ctx.Done():
	}
	_ = connection.SetReadDeadline(time.Now())
	<-closed
	if watched != nil && !errors.Is(watched, os.ErrDeadlineExceeded) {
		result.err = errors.New("closed by the far side: the proxy could not reach the target")
	} else if err = tools.Answer(ctx, connection, reader, target); err != nil {
		result.err = fmt.Errorf("target did not answer through the proxy: %w", err)
	} else {
		result.elapsed = time.Since(started)
	}
	return result
}

func (server *Server) watchPort(port int) (chan string, func()) {
	waiter := make(chan string, 1)
	server.mutex.Lock()
	server.probe.waiters[port] = waiter
	server.mutex.Unlock()
	return waiter, func() {
		server.mutex.Lock()
		delete(server.probe.waiters, port)
		server.mutex.Unlock()
	}
}

func (server *Server) findTrial(port int, elapsed time.Duration) (trialResult, bool) {
	if connection, found := server.findConnection(port); found {
		result := trialResult{elapsed: elapsed}
		result.rule, result.chain = connectionRule(connection)
		return result, true
	}
	return trialResult{chain: []string{}}, false
}

func (server *Server) findConnection(port int) (router.Connection, bool) {
	connections, err := server.mihomo.Connections()
	if err != nil {
		return router.Connection{}, false
	}
	for _, connection := range connections.Items {
		if connection.Metadata.SourcePort == strconv.Itoa(port) {
			return connection, true
		}
	}
	return router.Connection{}, false
}

func (server *Server) credentials(user string) string {
	if user == "" {
		return ""
	}
	return base64.StdEncoding.EncodeToString([]byte(user + ":" + server.probe.secret))
}

func (server *Server) settleFor(snapshot config.Config,
	wait time.Duration) func([]string) time.Duration {
	return func(chain []string) time.Duration {
		if len(chain) == 0 {
			return 0
		}
		owner := router.Owner(chain[len(chain)-1])
		for _, outbound := range snapshot.Outbounds {
			if outbound.ID == owner && (outbound.Type == config.TypeSocks5 ||
				outbound.Type == config.TypeHTTP) {
				return wait
			}
		}
		return 0
	}
}

func (server *Server) probeAddress() string {
	return net.JoinHostPort("127.0.0.1", strconv.Itoa(server.probe.port))
}

func (server *Server) mixedAddress(settings config.Settings) string {
	host := cmp.Or(server.options.ProxyBind, settings.BindAddress)
	if address, err := netip.ParseAddr(host); err != nil || address.IsUnspecified() {
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, strconv.Itoa(settings.MixedPort))
}

func (server *Server) checkRoute(ctx context.Context, snapshot config.Config,
	target string) routeCheck {
	trial := server.trial(ctx, server.mixedAddress(snapshot.Settings), "", target,
		server.settleFor(snapshot, proxySettle))
	result := routeCheck{Rule: trial.rule, Chain: trial.chain,
		Latency: milliseconds(trial.elapsed), Proxied: trial.proxied}
	if trial.err != nil {
		result.Error = trial.err.Error()
	}
	if len(result.Chain) != 0 {
		result.Target = router.Owner(result.Chain[0])
	}
	result.Key, result.Name = server.nameRoute(snapshot, result.Rule)
	return result
}

func (server *Server) nameRoute(snapshot config.Config, rule string) (string, string) {
	key, name := server.originOf(rule), ""
	if key == router.OriginDefault {
		name = defaultName
	}
	for index, route := range snapshot.Routes {
		if route.Key == key && key != "" {
			name = cmp.Or(route.ID, "Route "+strconv.Itoa(index+1))
		}
	}
	return key, name
}

// NOTE: The first rule of the router with the text "Type(payload)" is the one that matched.
func (server *Server) originOf(rule string) string {
	server.mutex.Lock()
	origins := server.layout.Origins
	server.mutex.Unlock()
	_, rules, err := server.mihomo.Rules()
	if err != nil || len(rules) != len(origins) || rule == "" {
		return ""
	}
	for index, item := range rules {
		text := item.Type
		if item.Payload != "" {
			text += "(" + item.Payload + ")"
		}
		if text == rule && origins[index] != "" {
			return origins[index]
		}
	}
	return ""
}

func (server *Server) probeTargets(snapshot config.Config) []config.Outbound {
	server.mutex.Lock()
	probe := server.layout.Probe
	server.mutex.Unlock()
	result := []config.Outbound{}
	if _, found := probe[config.TargetDirect]; found {
		result = append(result, config.Outbound{ID: config.TargetDirect, Type: "direct"})
	}
	for _, outbound := range snapshot.Outbounds {
		if _, found := probe[outbound.ID]; found {
			result = append(result, outbound)
		}
	}
	return result
}

func (server *Server) probeUser(id string) (string, error) {
	server.mutex.Lock()
	defer server.mutex.Unlock()
	if user, found := server.layout.Probe[id]; found {
		return user, nil
	}
	return "", fmt.Errorf("outbound '%v' is not active in the router", id)
}

func (server *Server) probeTransport(id string) (tools.Transport, error) {
	server.mutex.Lock()
	defer server.mutex.Unlock()
	user, found := server.layout.Probe[id]
	if !found {
		return tools.Transport{}, fmt.Errorf("outbound '%v' is not active in the router", id)
	}
	sources := []int{}
	if first, found := server.layout.Sources[id]; found {
		for index := range router.ProbeSourceSize {
			sources = append(sources, first+index)
		}
	}
	return tools.ProxyTransport(server.probeAddress(), user, server.probe.secret, sources), nil
}

func (server *Server) resolveVia(ctx context.Context, text string, host string) resolverCheck {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	result, started := resolverCheck{Server: text, Addresses: []string{}}, time.Now()
	serverText, exit, _ := strings.Cut(text, "#")
	var addresses []string
	var err error
	if serverText == systemResolver {
		addresses, err = net.DefaultResolver.LookupHost(ctx, host)
	} else if parsed, problem := config.ParseDNSServer(serverText); problem != nil {
		err = problem
	} else if transport, problem := server.probeTransport(cmp.Or(exit,
		config.TargetDirect)); problem != nil {
		err = problem
	} else {
		addresses, err = tools.Lookup(ctx, transport, parsed, host)
	}
	if result.Latency = milliseconds(time.Since(started)); err != nil {
		result.Error = err.Error()
	} else if len(addresses) == 0 {
		result.Error = "no addresses"
	} else {
		result.Addresses = addresses
	}
	return result
}

// NOTE: A server of the host that stopped answering (the host moved to another network and
// the list did not follow) leaves every name of a captured host without an answer. The
// servers that stand in for the resolver of the host are asked through DIRECT, as the router
// asks them; a warning stays while none of them answers.
func (server *Server) watchHost() {
	snapshot := server.store.Snapshot()
	server.mutex.Lock()
	running, system, source := server.running, server.system, server.source
	server.mutex.Unlock()
	if !running || !server.options.HostNetwork || !snapshot.Settings.Capture ||
		len(snapshot.Settings.DNS.Servers) != 0 {
		server.warnHost("", nil)
	} else if transport, err := server.probeTransport(config.TargetDirect); err != nil {
		server.warnHost("", nil)
	} else if server.checking.CompareAndSwap(false, true) {
		targets := []string{}
		for _, address := range router.SystemServers(router.Options{Capture: true,
			System: system}) {
			targets = append(targets, net.JoinHostPort(address, dnsPort))
		}
		go func() {
			defer server.checking.Store(false)
			server.checkHost(transport, targets, source)
		}()
	}
}

func (server *Server) checkHost(transport tools.Transport, targets []string, source string) {
	ctx, cancel := context.WithTimeout(context.Background(), hostCheckTimeout)
	defer cancel()
	failures, group := make([]error, len(targets)), sync.WaitGroup{}
	for index, target := range targets {
		group.Go(func() {
			failures[index] = tools.Ask(ctx, transport.Packet, target)
		})
	}
	group.Wait()
	reasons := []string{}
	for _, err := range failures {
		if err != nil {
			reasons = append(reasons, err.Error())
		}
	}
	servers := strings.Join(targets, ", ")
	if source != "" {
		servers = fmt.Sprintf("%v from %v", servers, source)
	}
	if len(targets) == 0 || len(reasons) < len(targets) {
		server.warnHost("", nil)
	} else {
		server.warnHost(fmt.Sprintf("DNS servers of the host do not answer (%v): names of the "+
			"host do not resolve; if the host moved to another network, restart the container "+
			"or set the default DNS servers in Settings", servers), reasons)
	}
}

func (server *Server) warnHost(warning string, reasons []string) {
	server.mutex.Lock()
	previous := server.silent
	server.silent = warning
	server.mutex.Unlock()
	if warning == previous {
		return
	} else if warning == "" {
		server.options.Logf("DNS servers of the host: the warning is cleared")
	} else {
		server.options.Logf("%v; %v", warning, strings.Join(reasons, "; "))
	}
}

func (server *Server) lookup(request *http.Request, _ session) (any, error) {
	body := toolRequest{}
	if err := decode(request, &body); err != nil {
		return nil, err
	} else if err = body.normalize(); err != nil {
		return nil, err
	} else if !server.mihomo.State().Running {
		return nil, fail(http.StatusConflict, "router is not running")
	}
	return server.inspect(request.Context(), body), nil
}

func (server *Server) inspect(ctx context.Context, body toolRequest) lookupResult {
	snapshot, links := server.store.Snapshot(), server.manager.Status()
	target := net.JoinHostPort(body.Host, strconv.Itoa(body.Port))
	result := lookupResult{Host: body.Host, Port: body.Port, Addresses: []string{},
		Outbounds: []outboundCheck{}}
	resolvers := router.Resolvers(snapshot, links)
	targets := server.probeTargets(snapshot)
	result.Outbounds = make([]outboundCheck, len(targets))
	group := sync.WaitGroup{}
	group.Go(func() {
		result.Route = server.checkRoute(ctx, snapshot, target)
	})
	group.Go(func() {
		if _, err := netip.ParseAddr(body.Host); err == nil {
			result.Addresses = []string{body.Host}
		} else if addresses, err := server.mihomo.Resolve(ctx, body.Host); err != nil {
			result.Problem = err.Error()
		} else {
			result.Addresses = addresses
		}
	})
	server.mutex.Lock()
	system := router.SystemServers(router.Options{System: server.system,
		Capture: server.options.HostNetwork && snapshot.Settings.Capture})
	server.mutex.Unlock()
	for index, outbound := range targets {
		servers := resolvers[outbound.ID]
		if len(servers) == 0 {
			servers = system
		}
		group.Go(func() {
			result.Outbounds[index] = server.checkOutbound(ctx, outbound, links, servers,
				body.Host, target)
		})
	}
	group.Wait()
	return result
}

func (server *Server) checkOutbound(ctx context.Context, outbound config.Outbound,
	links map[string]link.Status, resolvers []string, host string, target string) outboundCheck {
	result := outboundCheck{ID: outbound.ID, Type: outbound.Type, State: links[outbound.ID].State,
		Resolvers: make([]resolverCheck, len(resolvers))}
	if outbound.ID == config.TargetDirect {
		result.State = link.StateUp
	}
	group := sync.WaitGroup{}
	if _, err := netip.ParseAddr(host); err != nil {
		for index, text := range resolvers {
			group.Go(func() {
				result.Resolvers[index] = server.resolveVia(ctx, text, host)
			})
		}
	} else {
		result.Resolvers = []resolverCheck{}
	}
	group.Go(func() {
		user, err := server.probeUser(outbound.ID)
		if err != nil {
			result.Connect.Error = err.Error()
			return
		}
		trial := server.trial(ctx, server.probeAddress(), user, target, settleProxy(outbound,
			proxySettle))
		if result.Connect.Proxied = trial.proxied; trial.err != nil {
			result.Connect.Error = trial.err.Error()
		} else {
			result.Connect.Latency = milliseconds(trial.elapsed)
		}
	})
	if _, port, _ := net.SplitHostPort(target); port == quicPort {
		group.Go(func() {
			result.QUIC = server.checkQUIC(ctx, outbound.ID, target)
		})
	}
	group.Wait()
	return result
}

// NOTE: QUIC sites and games use UDP: a QUIC handshake with the target through the outbound
// tells that UDP passes it. Only port 443 is tried, where QUIC (HTTP/3) is expected.
func (server *Server) checkQUIC(ctx context.Context, id string, target string) *connectCheck {
	ctx, cancel := context.WithTimeout(ctx, quicTimeout)
	defer cancel()
	result, started := &connectCheck{}, time.Now()
	if transport, err := server.probeTransport(id); err != nil {
		result.Error = err.Error()
	} else if err = tools.Handshake(ctx, transport.Packet, target); err != nil {
		result.Error = err.Error()
	} else {
		result.Latency = milliseconds(time.Since(started))
	}
	return result
}

func (server *Server) ping(request *http.Request, _ session) (any, error) {
	body := toolRequest{}
	if err := decode(request, &body); err != nil {
		return nil, err
	} else if err = body.normalize(); err != nil {
		return nil, err
	} else if !server.mihomo.State().Running {
		return nil, fail(http.StatusConflict, "router is not running")
	}
	address, err := netip.ParseAddr(body.Host)
	if err != nil {
		addresses, err := server.mihomo.Resolve(request.Context(), body.Host)
		if err != nil {
			return nil, fail(http.StatusBadRequest, "%v", err)
		}
		address, _ = netip.ParseAddr(addresses[0])
	}
	return server.pingAll(request.Context(), body, address), nil
}

func (server *Server) pingAll(ctx context.Context, body toolRequest,
	address netip.Addr) pingResult {
	snapshot, links := server.store.Snapshot(), server.manager.Status()
	result := pingResult{Host: body.Host, Address: address.String(), Port: body.Port,
		Count: body.Count, Capture: server.options.HostNetwork && snapshot.Settings.Capture}
	result.System, result.Blocked = systemPing(snapshot, links, address, server.geoip.Networks)
	if _, err := netip.ParseAddr(body.Host); err != nil {
		// NOTE: The DNS of the capture answers every name with fake-IP, and mihomo answers an
		// echo request to fake-IP itself at once, past the rules and the target.
		result.Fake = result.Capture
	}
	targets := server.probeTargets(snapshot)
	result.Outbounds = make([]pingCheck, len(targets))
	group := sync.WaitGroup{}
	for index, outbound := range targets {
		group.Go(func() {
			result.Outbounds[index] = server.pingVia(ctx, outbound, links, address, body.Port,
				body.Count)
		})
	}
	group.Wait()
	return result
}

func (server *Server) pingVia(ctx context.Context, outbound config.Outbound,
	links map[string]link.Status, address netip.Addr, port int, count int) pingCheck {
	result := pingCheck{ID: outbound.ID, Type: outbound.Type, State: links[outbound.ID].State,
		Method: methodICMP, Sent: count, Replies: []tools.Reply{}}
	if outbound.ID == config.TargetDirect {
		result.State = link.StateUp
	}
	path, err := server.manager.Path(outbound.ID)
	if err != nil {
		result.Error = err.Error()
		return result
	} else if result.Path = path; path.Proxy {
		result.Method = methodTCP
		return server.pingTCP(ctx, outbound, result, net.JoinHostPort(address.String(),
			strconv.Itoa(port)))
	}
	arguments := []string{"-n", "-c", strconv.Itoa(count), "-i", "0.2", "-W", "1"}
	if path.Mark != 0 {
		arguments = append(arguments, "-m", strconv.Itoa(path.Mark))
	}
	if path.Device != "" {
		arguments = append(arguments, "-I", path.Device)
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(count)*time.Second+probeTimeout)
	defer cancel()
	output, err := exec.CommandContext(ctx, cmp.Or(server.options.Tools.Ping, "ping"),
		append(arguments, address.String())...).CombinedOutput()
	if result.Replies = tools.ParsePing(string(output)); len(result.Replies) == 0 && err != nil {
		result.Error = cmp.Or(lastOutputLine(string(output)), err.Error())
	}
	return result
}

func (server *Server) pingTCP(ctx context.Context, outbound config.Outbound, result pingCheck,
	target string) pingCheck {
	user, err := server.probeUser(result.ID)
	if err != nil {
		result.Error = err.Error()
		return result
	}
	trials, group := make([]trialResult, result.Sent), sync.WaitGroup{}
	for index := range result.Sent {
		group.Go(func() {
			select {
			case <-time.After(time.Duration(index) * pingInterval):
				trials[index] = server.trial(ctx, server.probeAddress(), user, target,
					settleProxy(outbound, proxySettle))
			case <-ctx.Done():
				trials[index] = trialResult{err: ctx.Err()}
			}
		})
	}
	group.Wait()
	for index, trial := range trials {
		if trial.err != nil {
			result.Error = trial.err.Error()
		} else {
			result.Replies = append(result.Replies, tools.Reply{Sequence: index + 1,
				Time: milliseconds(trial.elapsed)})
		}
	}
	if len(result.Replies) != 0 {
		result.Error = ""
	}
	return result
}

func (server *Server) timing(request *http.Request, _ session) (any, error) {
	body := timingRequest{}
	if err := decode(request, &body); err != nil {
		return nil, err
	} else if address, err := body.normalize(); err != nil {
		return nil, err
	} else if !server.mihomo.State().Running {
		return nil, fail(http.StatusConflict, "router is not running")
	} else {
		return server.measure(request.Context(), address, body.Count), nil
	}
}

// NOTE: The router DNS answer is asked first, so the requests find it in the cache and the
// DNS stage is shown apart. The ways are measured at once, the runs of one way in turn.
func (server *Server) measure(ctx context.Context, address *url.URL, count int) timingResult {
	snapshot, links := server.store.Snapshot(), server.manager.Status()
	result := timingResult{URL: address.String(), Host: address.Hostname(), Count: count,
		Addresses: []string{}}
	if _, err := netip.ParseAddr(result.Host); err == nil {
		result.Addresses = []string{result.Host}
	} else {
		started := time.Now()
		addresses, err := server.mihomo.Resolve(ctx, result.Host)
		if result.DNS = milliseconds(time.Since(started)); err != nil {
			result.Problem = err.Error()
		} else {
			result.Addresses = addresses
		}
	}
	targets := server.probeTargets(snapshot)
	result.Outbounds = make([]pathTiming, len(targets))
	group := sync.WaitGroup{}
	group.Go(func() {
		result.Route = server.timeRoute(ctx, snapshot, address, count)
	})
	for index, outbound := range targets {
		group.Go(func() {
			result.Outbounds[index] = server.timeOutbound(ctx, outbound, links, address, count)
		})
	}
	group.Wait()
	return result
}

func (server *Server) timeRoute(ctx context.Context, snapshot config.Config, address *url.URL,
	count int) routeTiming {
	result := routeTiming{Chain: []string{}, Runs: []stageTiming{}}
	for range count {
		run, connection := server.timeRun(ctx, server.mixedAddress(snapshot.Settings), "", address)
		if result.Runs = append(result.Runs, run); connection.ID != "" && result.Rule == "" {
			result.Rule, result.Chain = connectionRule(connection)
		}
	}
	if len(result.Chain) != 0 {
		result.Target = router.Owner(result.Chain[0])
	}
	result.Key, result.Name = server.nameRoute(snapshot, result.Rule)
	return result
}

func (server *Server) timeOutbound(ctx context.Context, outbound config.Outbound,
	links map[string]link.Status, address *url.URL, count int) pathTiming {
	result := pathTiming{ID: outbound.ID, Type: outbound.Type, State: links[outbound.ID].State,
		Runs: []stageTiming{}}
	if outbound.ID == config.TargetDirect {
		result.State = link.StateUp
	}
	user, err := server.probeUser(outbound.ID)
	if err != nil {
		result.Error = err.Error()
		return result
	}
	for range count {
		run, _ := server.timeRun(ctx, server.probeAddress(), user, address)
		result.Runs = append(result.Runs, run)
	}
	return result
}

// NOTE: The connection of the router is looked up while the request runs: it leaves the list
// of mihomo when it closes, and its start is when the dial to the target was ready.
func (server *Server) timeRun(ctx context.Context, proxy string, user string,
	address *url.URL) (stageTiming, router.Connection) {
	ctx, cancel := context.WithTimeout(ctx, timingTimeout)
	defer cancel()
	dialer, found := net.Dialer{}, router.Connection{}
	connection, err := dialer.DialContext(ctx, "tcp", proxy)
	if err != nil {
		return stageTiming{Error: fmt.Sprintf("failed to connect to router '%v': %v", proxy,
			err)}, found
	}
	defer connection.Close()
	port := connection.LocalAddr().(*net.TCPAddr).Port
	waiter, forget := server.watchPort(port)
	defer forget()
	target := net.JoinHostPort(address.Hostname(), cmp.Or(address.Port(),
		strconv.Itoa(schemePorts[address.Scheme])))
	started := time.Now()
	tunnel, err := tools.Tunnel(ctx, connection, target, server.credentials(user))
	if err != nil {
		return stageTiming{Error: err.Error(), Total: milliseconds(time.Since(started))}, found
	}
	watch, stop := make(chan router.Connection, 1), make(chan struct{})
	go func() {
		ticker := time.NewTicker(timingPoll)
		defer ticker.Stop()
		for {
			if item, ok := server.findConnection(port); ok {
				watch <- item
				return
			}
			select {
			case <-stop:
				return
			case <-ticker.C:
			}
		}
	}()
	marks, err := tools.Fetch(ctx, tunnel, address, started)
	close(stop)
	select {
	case found = <-watch:
	default:
		found, _ = server.findConnection(port)
	}
	if err != nil {
		result := stageTiming{Error: err.Error(), Total: milliseconds(time.Since(started))}
		select {
		case line := <-waiter:
			if trial := parseTrial(line, 0); trial.err != nil {
				result.Error = trial.err.Error()
			}
		case <-time.After(lateLine):
		}
		return result, found
	}
	dial := time.Duration(0)
	if !found.Start.IsZero() {
		dial = max(found.Start.Sub(started), time.Microsecond)
	}
	return splitStages(marks, dial), found
}
