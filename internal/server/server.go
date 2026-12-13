package server

import (
	"cmp"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"proximity/internal/auth"
	"proximity/internal/clock"
	"proximity/internal/config"
	"proximity/internal/geoip"
	"proximity/internal/link"
	"proximity/internal/router"
	"proximity/internal/sites"
)

type Options struct {
	Version        string
	Listen         string
	TLS            bool
	TLSCertificate string
	TLSKey         string
	ConfigPath     string
	RunPath        string
	GeodataPath    string
	Executable     string
	MihomoBinary   string
	HostNetwork    bool
	ProxyBind      string
	Tools          link.Tools
	Clock          *clock.Clock
	Logf           func(format string, arguments ...any)
}

type Server struct {
	// NOTE: The resolver of the system for Tools; tests replace it, a host captured by
	// Proximity answers every name with fake-IP.
	lookupSystem func(ctx context.Context, host string) ([]string, error)
	options   Options
	store     *config.Store
	manager   *link.Manager
	clock     *clock.Clock
	mihomo    *router.Mihomo
	tracker   *router.Tracker
	geoip     *geoip.Database
	journal   *serverJournal
	dirty     chan struct{}
	started   time.Time
	instance  string
	mutex     sync.Mutex
	warnings  []string
	failure   string
	layout    router.Layout
	probe     probeState
	dnsHosts  map[string][]string
	names     []string
	system    []string
	source    string
	silent    string
	checking  atomic.Bool
	naming    bool
	captured  bool
	running   bool
	restart   bool
	requested int64
	served    int64
	statePath string
	mux       *http.ServeMux
	traced    map[string]tracedConnection
	guard     *loginGuard
	tls       *tls.Certificate
	sites     *sites.Server
}

type tracedConnection struct {
	outbound string
	inbound  string
	text     string
	started  time.Time
	upload   int64
	download int64
}

type traceLines struct {
	outbounds map[string][]string
	inbounds  map[string][]string
}

type routerState struct {
	Running bool `json:"running"`
}

type session struct {
	user  config.User
	level int
}

type statusError struct {
	code    int
	message string
}

type action func(request *http.Request, session session) (any, error)

const cookieName = "proximity_session"
const sessionLifetime = 7 * 24 * time.Hour
const maxBodySize = 4 << 20
const maxBackupSize = 512 << 20
const sitesFolder = "static"
const pollInterval = 500 * time.Millisecond
const nameTimeout = 5 * time.Second
const geoipFile = "geoip.metadb"
const nameInterval = 5 * time.Minute
const measureInterval = 2 * time.Second
const saveInterval = 30 * time.Second
const failedLoginDelay = 700 * time.Millisecond
const controlTimeout = 30 * time.Second
const controlPoll = 50 * time.Millisecond
const routerStateName = "router.json"
const instanceHeader = "X-Proximity-Instance"

var geodataFiles = []string{geoipFile, "geosite.dat", "geoip.dat"}

func New(options Options) (*Server, error) {
	result, err := internalNew(options)
	if err != nil {
		return nil, fmt.Errorf("server.New failed: %w", err)
	}
	return result, nil
}

func internalNew(options Options) (*Server, error) {
	journal := makeServerJournal(options.Logf, journalLimit)
	options.Logf = journal.record
	store, err := config.Open(options.ConfigPath)
	if err != nil {
		return nil, err
	}
	if problems := store.Problems(); len(problems.Items) != 0 {
		options.Logf("configuration has %v problems, the damaged file is kept as '%v'",
			len(problems.Items), problems.Backup)
		for _, item := range problems.Items {
			options.Logf("configuration problem: %v '%v': %v", item.Kind, item.ID, item.Reason)
		}
	}
	certificate, message, err := loadCertificate(options)
	if err != nil {
		return nil, err
	} else if message != "" {
		options.Logf("%v", message)
	}
	if message, err := auth.Bootstrap(store); err != nil {
		return nil, err
	} else if message != "" {
		options.Logf("%v", message)
	}
	server := &Server{options: options, store: store, dirty: make(chan struct{}, 1),
		started: time.Now(), warnings: []string{}, mux: http.NewServeMux(),
		traced: map[string]tracedConnection{}, clock: options.Clock,
		probe: probeState{waiters: map[int]chan string{}}, dnsHosts: map[string][]string{},
		guard: makeLoginGuard(time.Now), tls: certificate, journal: journal,
		lookupSystem: net.DefaultResolver.LookupHost}
	if server.probe.port, server.probe.secret, err = makeProbe(); err != nil {
		return nil, err
	} else if server.sites, err = sites.New(filepath.Join(options.ConfigPath, sitesFolder),
		options.Logf); err != nil {
		return nil, err
	}
	if server.clock == nil {
		server.clock = clock.NewWith(filepath.Join(options.RunPath, "clock.json"),
			server.queryTime, clock.KernelSynchronized)
	}
	server.clock.SetLog(func(format string, arguments ...any) {
		options.Logf("time: "+format, arguments...)
	})
	// NOTE: An open page compares this value with the one it saw first and reloads itself
	// after a restart or an update.
	server.instance = strconv.FormatInt(server.started.UnixNano(), 36)
	home := filepath.Join(options.ConfigPath, "mihomo")
	server.tracker = router.NewTracker(filepath.Join(options.ConfigPath, "state.json"))
	server.geoip = geoip.NewDatabase(filepath.Join(home, geoipFile))
	if server.manager, err = link.NewManager(link.Options{Directory: options.RunPath,
		StateDir: options.ConfigPath, Executable: options.Executable, Tools: options.Tools,
		HostNetwork: options.HostNetwork, Changed: server.notify, Clock: server.clock,
		Resolve: server.resolve, Static: server.sites.Address()}); err != nil {
		return nil, err
	} else if server.mihomo, err = router.NewMihomo(options.MihomoBinary, home,
		filepath.Join(options.RunPath, "mihomo.sock"), server.print); err != nil {
		return nil, err
	}
	for _, name := range geodataFiles {
		source, target := filepath.Join(options.GeodataPath, name), filepath.Join(home, name)
		if _, err = os.Stat(target); err == nil || options.GeodataPath == "" {
			continue
		} else if data, err := os.ReadFile(source); err == nil {
			if err = config.WriteFile(target, data); err != nil {
				return nil, err
			}
		}
	}
	server.statePath = filepath.Join(options.ConfigPath, routerStateName)
	running, err := readRouterState(server.statePath)
	if err != nil {
		options.Logf("%v", err)
	}
	autostart := store.Snapshot().Settings.Autostart
	if !autostart {
		options.Logf("router is stopped: autostart is disabled")
	} else if !running {
		options.Logf("router is stopped: it was stopped before the restart")
	}
	if _, err = server.control(running && autostart, false); err != nil {
		return nil, err
	}
	store.Subscribe(server.notify)
	server.register()
	return server, nil
}

func acceptsGzip(header string) bool {
	for item := range strings.SplitSeq(header, ",") {
		name, weight, _ := strings.Cut(item, ";")
		if strings.TrimSpace(name) != "gzip" {
			continue
		} else if quality, ok := strings.CutPrefix(strings.TrimSpace(weight), "q="); !ok {
			return true
		} else if value, err := strconv.ParseFloat(quality, 64); err == nil && value > 0 {
			return true
		}
	}
	return false
}

func traceSize(value int64) string {
	units, size, index := []string{"B", "KB", "MB", "GB", "TB"}, float64(value), 0
	for size >= 1024 && index < 4 {
		size, index = size/1024, index+1
	}
	if index == 0 {
		return fmt.Sprintf("%v B", value)
	}
	return fmt.Sprintf("%.1f %v", size, units[index])
}

func readRouterState(path string) (bool, error) {
	state := routerState{Running: true}
	if data, err := os.ReadFile(path); errors.Is(err, os.ErrNotExist) {
		return true, nil
	} else if err != nil {
		return true, fmt.Errorf("failed to read file '%v': %w", path, err)
	} else if err = json.Unmarshal(data, &state); err != nil {
		return true, fmt.Errorf("failed to decode file '%v': %w", path, err)
	}
	return state.Running, nil
}

func fail(code int, format string, arguments ...any) error {
	return &statusError{code: code, message: fmt.Sprintf(format, arguments...)}
}

func decode(request *http.Request, target any) error {
	return decodeLimited(request, target, maxBodySize)
}

func decodeLimited(request *http.Request, target any, limit int64) error {
	decoder := json.NewDecoder(http.MaxBytesReader(nil, request.Body, limit))
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("failed to decode request: %w", err)
	}
	return nil
}

func (failure *statusError) Error() string {
	return failure.message
}

func (server *Server) Run(ctx context.Context) error {
	listener := &http.Server{Addr: server.options.Listen, Handler: server.mux,
		ReadHeaderTimeout: 10 * time.Second}
	failures, finished := make(chan error, 1), make(chan struct{})
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	go func() {
		if server.tls == nil {
			failures <- listener.ListenAndServe()
		} else {
			listener.TLSConfig = &tls.Config{Certificates: []tls.Certificate{*server.tls},
				MinVersion: tls.VersionTLS12}
			failures <- listener.ListenAndServeTLS("", "")
		}
	}()
	go func() {
		server.loop(ctx)
		close(finished)
	}()
	go server.mihomo.Watch(ctx, server.observe)
	server.notify()
	var failure error
	select {
	case <-ctx.Done():
	case failure = <-failures:
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = listener.Shutdown(shutdown)
	stop()
	<-finished
	server.manager.Close()
	server.clock.Close()
	server.mihomo.Close()
	server.sites.Close()
	if err := server.tracker.Save(); err != nil {
		server.options.Logf("%v", err)
	}
	if failure != nil && !errors.Is(failure, http.ErrServerClosed) {
		return fmt.Errorf("failed to serve '%v': %w", server.options.Listen, failure)
	}
	return nil
}

// NOTE: A name from the configuration (a proxy server, a VPN remote, a check target, a time
// server) is asked from the resolver of the router, so it follows the DNS servers of the
// routes; the resolver of the system answers only while the router does not run.
func (server *Server) resolve(ctx context.Context, host string) ([]string, error) {
	if server.mihomo != nil && server.mihomo.State().Running {
		return server.mihomo.Resolve(ctx, host)
	}
	return link.SystemResolve(ctx, host)
}

// NOTE: A DNS server of an outbound given by name is asked through the servers of the same
// outbound (the router pins it there) and its addresses go to the hosts of the router, which
// mihomo uses to reach the server. A name without an answer keeps its earlier addresses.
func (server *Server) resolveNames(names []string) {
	result := map[string][]string{}
	server.mutex.Lock()
	previous := maps.Clone(server.dnsHosts)
	server.mutex.Unlock()
	for _, name := range names {
		ctx, cancel := context.WithTimeout(context.Background(), nameTimeout)
		if addresses, err := server.manager.Lookup(ctx, name); err == nil {
			result[name] = addresses
		} else if addresses, found := previous[name]; found {
			result[name] = addresses
			server.options.Logf("DNS server name '%v' is not resolved, kept %v: %v", name,
				strings.Join(addresses, ", "), err)
		} else {
			server.options.Logf("DNS server name '%v' is not resolved: %v", name, err)
		}
		cancel()
	}
	server.mutex.Lock()
	changed := !maps.EqualFunc(result, server.dnsHosts, slices.Equal)
	server.dnsHosts, server.naming = result, false
	server.mutex.Unlock()
	if changed {
		for name, addresses := range result {
			server.options.Logf("DNS server name '%v' is resolved to %v", name,
				strings.Join(addresses, ", "))
		}
		server.notify()
	}
}

// NOTE: An address in the hosts of the router stays there until the name is asked again: the
// names are asked after every apply and every 5 minutes, so a moved server is followed.
func (server *Server) refreshNames() {
	server.mutex.Lock()
	defer server.mutex.Unlock()
	if len(server.names) != 0 {
		server.startNames()
	}
}

func (server *Server) startNames() {
	if !server.naming {
		server.naming = true
		go server.resolveNames(server.names)
	}
}

// NOTE: The name of an NTP server is asked from the DNS servers of the host first, past the
// router and the capture (link.DirectResolve), and only then through the router.
func (server *Server) queryTime(ctx context.Context, address string, mark int) (time.Duration,
	error) {
	if server.manager == nil {
		return clock.Query(ctx, address, mark)
	}
	resolveFuncs := []link.ResolveFunc{}
	if system, _ := link.HostServers(server.options.Tools.ResolvConf); len(system) != 0 {
		resolveFuncs = append(resolveFuncs, link.DirectResolve(system, mark))
	}
	target, err := link.ResolveTarget(ctx, address, append(resolveFuncs, server.resolve)...)
	if err != nil {
		return 0, fmt.Errorf("failed to resolve NTP server '%v': %w", address, err)
	}
	offset, err := clock.Query(ctx, target, mark)
	if err != nil && target != address {
		return 0, fmt.Errorf("failed to query NTP server '%v': %w", address, err)
	}
	return offset, err
}

func (server *Server) print(line string) {
	server.options.Logf("mihomo: %v", line)
}

func (server *Server) notify() {
	select {
	case server.dirty <- struct{}{}:
	default:
	}
}

func (server *Server) loop(ctx context.Context) {
	poll, save := time.NewTicker(pollInterval), time.NewTicker(saveInterval)
	defer poll.Stop()
	defer save.Stop()
	measured, watched, named, checked := time.Now(), time.Now(), time.Now(), time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		case <-server.dirty:
			server.synchronize()
		case <-poll.C:
			server.capture()
			connections, err := server.mihomo.Connections()
			if err == nil {
				server.tracker.Update(connections, server.manager.Counters())
				server.trace(connections)
			}
			if err == nil && time.Since(measured) >= measureInterval {
				server.tracker.UpdateInbounds(connections, server.manager.InboundCounters())
				server.countHits()
				measured = time.Now()
			}
			if time.Since(watched) >= measureInterval {
				server.watchSystem()
				watched = time.Now()
			}
			if time.Since(named) >= nameInterval {
				server.refreshNames()
				named = time.Now()
			}
			if time.Since(checked) >= hostCheckInterval {
				server.watchHost()
				checked = time.Now()
			}
		case <-save.C:
			if err := server.tracker.Save(); err != nil {
				server.options.Logf("%v", err)
			}
		}
	}
}

// NOTE: The resolver of the host changes with its network (another Wi-Fi, a VPN of the host):
// the router follows the servers that stand in for it while the host is captured.
func (server *Server) watchSystem() {
	if !server.options.HostNetwork {
		return
	}
	system, source := link.HostServers(server.options.Tools.ResolvConf)
	server.mutex.Lock()
	changed := !slices.Equal(system, server.system) || source != server.source
	server.mutex.Unlock()
	if changed {
		server.notify()
	}
}

func (server *Server) countHits() {
	server.mutex.Lock()
	origins := server.layout.Origins
	server.mutex.Unlock()
	if session, rules, err := server.mihomo.Rules(); err == nil {
		server.tracker.UpdateHits(session, origins, rules)
	}
}

func (server *Server) trace(connections router.Connections) {
	snapshot := server.store.Snapshot()
	outbounds, inbounds, networks := map[string]bool{}, map[string]bool{}, map[string]netip.Prefix{}
	active := len(server.traced) != 0
	for _, outbound := range snapshot.Outbounds {
		outbounds[outbound.ID], active = outbound.Verbose, active || outbound.Verbose
	}
	for _, inbound := range snapshot.Inbounds {
		if inbounds[inbound.ID], active = inbound.Verbose, active || inbound.Verbose; !inbound.Verbose {
			continue
		} else if prefix, found := inbound.Network(); found {
			networks[inbound.ID] = prefix
		}
	}
	if !active {
		return
	}
	lines, current := traceLines{outbounds: map[string][]string{},
		inbounds: map[string][]string{}}, map[string]tracedConnection{}
	for _, connection := range connections.Items {
		item, known := server.traced[connection.ID]
		if !known {
			item = tracedConnection{text: connection.Describe(), started: time.Now()}
			if outbounds[connection.Outbound()] {
				item.outbound = connection.Outbound()
			}
			if inbounds[connection.Metadata.Inbound] {
				item.inbound = connection.Metadata.Inbound
			} else if address, err := netip.ParseAddr(connection.Metadata.Source); err == nil {
				for id, prefix := range networks {
					if prefix.Contains(address) {
						item.inbound = id
					}
				}
			}
			if item.outbound == "" && item.inbound == "" {
				continue
			}
			lines.add(item, "connection "+item.text)
		}
		item.upload, item.download = connection.Upload, connection.Download
		current[connection.ID] = item
	}
	for id, item := range server.traced {
		if _, alive := current[id]; !alive {
			lines.add(item, fmt.Sprintf("closed after %.1f s, sent %v, received %v: %v",
				time.Since(item.started).Seconds(), traceSize(item.upload),
				traceSize(item.download), item.text))
		}
	}
	server.traced = current
	for id, items := range lines.outbounds {
		server.manager.TraceOutbound(id, items)
	}
	for id, items := range lines.inbounds {
		server.manager.TraceInbound(id, items)
	}
}

func (server *Server) control(running bool, restart bool) (int64, error) {
	server.mutex.Lock()
	defer server.mutex.Unlock()
	if data, err := json.Marshal(routerState{Running: running}); err != nil {
		return 0, fmt.Errorf("failed to encode router state: %w", err)
	} else if err = config.WriteFile(server.statePath, data); err != nil {
		return 0, fmt.Errorf("failed to save router state: %w", err)
	}
	server.running, server.restart = running, restart && running
	server.requested++
	return server.requested, nil
}

func (server *Server) await(sequence int64) bool {
	for deadline := time.Now().Add(controlTimeout); time.Now().Before(deadline); {
		server.mutex.Lock()
		served := server.served
		server.mutex.Unlock()
		if served >= sequence {
			return true
		}
		time.Sleep(controlPoll)
	}
	return false
}

func (server *Server) complete(sequence int64) {
	server.mutex.Lock()
	defer server.mutex.Unlock()
	server.served = max(server.served, sequence)
}

func (server *Server) capture() {
	snapshot := server.store.Snapshot()
	settings, ping := snapshot.Settings, []link.PingRule(nil)
	if settings.PingFilter {
		ping = router.Ping(snapshot, server.manager.Status(), server.geoip.Networks)
	}
	captured := server.manager.Capture(settings.Capture && server.active(), settings.IPv6, ping)
	server.mutex.Lock()
	defer server.mutex.Unlock()
	if server.captured != captured {
		server.options.Logf("host traffic capture is active: %v", captured)
	}
	server.captured = captured
}

func (server *Server) synchronize() {
	server.mutex.Lock()
	running, restart, sequence := server.running, server.restart, server.requested
	server.restart = false
	server.mutex.Unlock()
	defer server.complete(sequence)
	if !running || restart {
		server.mihomo.Stop()
	}
	snapshot := server.store.Snapshot()
	if !server.options.HostNetwork || !snapshot.Settings.Capture || !running {
		server.capture()
	}
	server.clock.Apply(server.clockOptions(snapshot.Settings))
	server.manager.SetActive(running, snapshot)
	server.manager.Apply(snapshot.Outbounds, snapshot.Settings)
	server.sites.Apply(snapshot.Outbounds)
	if removed := server.sites.Clean(snapshot.StaticHashes(), time.Now()); removed != 0 {
		server.options.Logf("removed %v unused files of static sites", removed)
	}
	links := server.manager.Status()
	for _, outbound := range snapshot.Outbounds {
		status, found := links[outbound.ID]
		wanted, active := outbound.UsesRoutes(), found && status.State == link.StateUp
		if !outbound.IsTunnel() {
			continue
		} else if changed, err := snapshot.SetRoutes(outbound.ID, wanted, active,
			status.Routes); err != nil || !changed {
			continue
		} else if err = server.store.Update(func(config *config.Config) error {
			_, err := config.SetRoutes(outbound.ID, wanted, active, status.Routes)
			return err
		}); err != nil {
			server.options.Logf("failed to save routes of '%v': %v", outbound.ID, err)
		} else {
			server.options.Logf("routes of '%v' changed (%v), active: %v", outbound.ID,
				len(status.Routes), wanted && active)
		}
	}
	snapshot = server.store.Snapshot()
	server.manager.ApplyInbounds(snapshot)
	server.tracker.SetCollected(snapshot.Outbounds)
	server.tracker.SetInbounds(snapshot.Inbounds)
	server.tracker.SetLimits(snapshot.Settings.UnreachableLimit,
		time.Duration(snapshot.Settings.UnreachableLifetime)*time.Second)
	generated, serving := snapshot.Clone(), server.manager.Serving()
	for index, inbound := range generated.Inbounds {
		if !serving[inbound.ID] && generated.InboundProblem(inbound) == "" {
			generated.Inbounds[index].Enabled = false
		}
	}
	system, source := link.HostServers(server.options.Tools.ResolvConf)
	server.mutex.Lock()
	hosts := maps.Clone(server.dnsHosts)
	changed := !slices.Equal(system, server.system) || source != server.source
	server.system, server.source = system, source
	server.mutex.Unlock()
	if changed && source != "" {
		server.options.Logf("DNS servers of the host: %v (from %v)", strings.Join(system, ", "),
			source)
	} else if changed {
		server.options.Logf("DNS servers of the host: none (no usable server in %v)",
			strings.Join(server.options.Tools.ResolvConf, ", "))
	}
	options := router.Options{Socket: server.mihomo.Socket(), ProxyBind: server.options.ProxyBind,
		Capture:   server.options.HostNetwork && snapshot.Settings.Capture,
		ProbePort: server.probe.port, ProbeSecret: server.probe.secret,
		ProbeSource: probeSourceBase, StaticPort: server.sites.Port(),
		StaticSecret: server.sites.Secret(), Hosts: hosts, System: system}
	data, warnings, err := router.Generate(generated, links, options)
	if err == nil && running {
		err = server.mihomo.Apply(data)
	}
	layout := router.Describe(generated, links, options)
	known := map[string]bool{router.OriginDefault: true}
	for _, route := range snapshot.Routes {
		known[route.Key] = true
	}
	for _, inbound := range snapshot.Inbounds {
		known[router.InboundOrigin(inbound.ID)] = true
	}
	server.tracker.KeepHits(known)
	server.capture()
	server.mutex.Lock()
	defer server.mutex.Unlock()
	if server.warnings, server.failure = warnings, ""; err == nil {
		server.layout, server.names = layout, nil
		if running {
			server.names = router.ServerNames(generated, links)
			server.startNames()
		}
	} else {
		server.failure = err.Error()
		server.options.Logf("failed to apply router configuration: %v", err)
	}
}

func (server *Server) identify(request *http.Request) session {
	cookie, err := request.Cookie(cookieName)
	if err != nil {
		return session{}
	}
	snapshot := server.store.Snapshot()
	user, err := auth.ParseToken(snapshot.Secret, cookie.Value, snapshot, time.Now())
	if err != nil {
		return session{}
	}
	return session{user: user, level: auth.Level(user.Role)}
}

func (server *Server) handle(pattern string, level int, action action) {
	server.mux.HandleFunc(pattern, func(writer http.ResponseWriter, request *http.Request) {
		started := time.Now()
		current := server.identify(request)
		var result any
		var err error
		if request.Method != http.MethodGet && request.Header.Get("X-Requested-With") == "" {
			err = fail(http.StatusForbidden, "request header does not exist")
		} else if current.level < level && current.level == 0 {
			err = fail(http.StatusUnauthorized, "authentication required")
		} else if current.level < level {
			err = fail(http.StatusForbidden, "access denied for role '%v'", current.user.Role)
		} else {
			result, err = action(request, current)
		}
		code, failure := http.StatusOK, &statusError{}
		if errors.As(err, &failure) {
			code, result = failure.code, map[string]string{"error": failure.message}
		} else if err != nil {
			code, result = http.StatusBadRequest, map[string]string{"error": err.Error()}
		} else if cookie, found := result.(*http.Cookie); found {
			http.SetCookie(writer, cookie)
			result = map[string]bool{"ok": true}
		}
		writer.Header().Set("Cache-Control", "no-store")
		writer.Header().Set(instanceHeader, server.instance)
		writer.Header().Set("X-Proximity-Time", fmt.Sprintf("%.2f",
			float64(time.Since(started).Microseconds())/1000))
		if file, found := result.(attachment); found {
			writer.Header().Set("Content-Type", file.kind)
			writer.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q",
				file.name))
			writer.WriteHeader(code)
			_, err = writer.Write(file.data)
		} else {
			writer.Header().Set("Content-Type", "application/json")
			writer.WriteHeader(code)
			err = json.NewEncoder(writer).Encode(result)
		}
		if err != nil {
			server.options.Logf("failed to write response '%v': %v", pattern, err)
		}
	})
}

func (server *Server) static(dist fs.FS) http.Handler {
	content, err := fs.Sub(dist, "dist")
	if err != nil {
		return http.NotFoundHandler()
	}
	files := http.FileServerFS(content)
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		path := strings.TrimPrefix(request.URL.Path, "/")
		if strings.HasPrefix(path, "api/") {
			http.NotFound(writer, request)
			return
		} else if _, err := fs.Stat(content, "index.html"); err != nil {
			http.Error(writer, "web UI is not built: run 'make web' before 'make build'",
				http.StatusServiceUnavailable)
			return
		} else if _, err := fs.Stat(content, path); err != nil || path == "" {
			request.URL.Path = "/"
			writer.Header().Set("Cache-Control", "no-cache")
		} else if strings.HasPrefix(path, "assets/") {
			writer.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			if _, err := fs.Stat(content, path+".gz"); err == nil {
				writer.Header().Set("Vary", "Accept-Encoding")
				if acceptsGzip(request.Header.Get("Accept-Encoding")) {
					writer.Header().Set("Content-Encoding", "gzip")
					writer.Header().Set("Content-Type", cmp.Or(mime.TypeByExtension(filepath.Ext(path)),
						"application/octet-stream"))
					request.URL.Path += ".gz"
				}
			}
		}
		files.ServeHTTP(writer, request)
	})
}

func (lines traceLines) add(item tracedConnection, line string) {
	if item.outbound != "" {
		lines.outbounds[item.outbound] = append(lines.outbounds[item.outbound], line)
	}
	if item.inbound != "" {
		lines.inbounds[item.inbound] = append(lines.inbounds[item.inbound], line)
	}
}

func (server *Server) clockOptions(settings config.Settings) clock.Options {
	servers, tolerance, interval := settings.TimeSync()
	result := clock.Options{Servers: servers, Tolerance: time.Duration(tolerance) * time.Second,
		Interval: time.Duration(interval) * time.Second,
		Wait:     time.Duration(settings.TimeWait) * time.Second, Disabled: settings.TimeCheckOff}
	if server.options.HostNetwork && settings.Capture {
		result.Mark = link.CaptureMark
	}
	return result
}
