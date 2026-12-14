package server

import (
	"archive/zip"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"proximity/internal/config"
	"proximity/internal/link"
	"proximity/internal/router"
	"proximity/internal/tools"
)

type attachment struct {
	name string
	kind string
	data []byte
}

type reportFile struct {
	name string
	data []byte
}

const reportTimeout = 5 * time.Second
const reportName = "example.com"
const redactedValue = "<redacted>"

var blockPattern = regexp.MustCompile(`(?s)<([a-z0-9-]+)>(.*?)</([a-z0-9-]+)>`)
var keyPattern = regexp.MustCompile(`(?im)^(\s*(?:PrivateKey|PresharedKey)\s*=\s*)\S.*$`)
var fileNamePattern = regexp.MustCompile(`[^A-Za-z0-9._-]+`)
var secretKeys = []string{"password", "username", "private-key", "pre-shared-key", "secret",
	"psk", "token"}

func mask(value string) string {
	if value == "" {
		return ""
	}
	return redactedValue
}

// NOTE: Inline blocks of an OpenVPN profile hold keys and certificates; the report keeps the
// directives and the names of the blocks, so it shows how the client is set up.
func maskBlocks(text string) string {
	return blockPattern.ReplaceAllStringFunc(text, func(block string) string {
		if parts := blockPattern.FindStringSubmatch(block); parts[1] != parts[3] {
			return block
		} else {
			return "<" + parts[1] + ">\n" + redactedValue + "\n</" + parts[3] + ">"
		}
	})
}

func maskOutbound(outbound config.Outbound) config.Outbound {
	outbound = outbound.Clone()
	if options := outbound.Socks5; options != nil {
		options.Username, options.Password = mask(options.Username), mask(options.Password)
	}
	if options := outbound.HTTP; options != nil {
		options.Username, options.Password = mask(options.Username), mask(options.Password)
	}
	if options := outbound.Hysteria2; options != nil {
		options.Password, options.ObfsPassword = mask(options.Password), mask(options.ObfsPassword)
	}
	if options := outbound.SSH; options != nil {
		options.Username, options.Password = mask(options.Username), mask(options.Password)
		options.PrivateKey = mask(options.PrivateKey)
		options.PrivateKeyPassphrase = mask(options.PrivateKeyPassphrase)
	}
	if options := outbound.OpenVPN; options != nil {
		options.Config = maskBlocks(options.Config)
		options.Username, options.Password = mask(options.Username), mask(options.Password)
		options.OTPKey, options.KeyPassword = mask(options.OTPKey), mask(options.KeyPassword)
	}
	if options := outbound.WireGuard; options != nil {
		options.Config = keyPattern.ReplaceAllString(options.Config, "${1}"+redactedValue)
	}
	if options := outbound.AmneziaWG; options != nil {
		options.Config = keyPattern.ReplaceAllString(options.Config, "${1}"+redactedValue)
	}
	return outbound
}

func maskInbound(inbound config.Inbound) config.Inbound {
	inbound = inbound.Clone()
	for index := range inbound.Users {
		inbound.Users[index].Password = mask(inbound.Users[index].Password)
	}
	if options := inbound.Socks5; options != nil {
		options.Key = mask(options.Key)
	}
	if options := inbound.OpenVPN; options != nil {
		options.CAKey, options.Key = mask(options.CAKey), mask(options.Key)
		options.ClientKey, options.TLSCrypt = mask(options.ClientKey), mask(options.TLSCrypt)
		options.OTPKey = mask(options.OTPKey)
	}
	return inbound
}

func maskConfig(source config.Config) config.Config {
	result := source.Clone()
	result.Secret, result.Legacy = mask(result.Secret), config.Legacy{}
	for index := range result.Users {
		result.Users[index].PasswordHash = mask(result.Users[index].PasswordHash)
	}
	for index, outbound := range result.Outbounds {
		result.Outbounds[index] = maskOutbound(outbound)
	}
	for index, inbound := range result.Inbounds {
		result.Inbounds[index] = maskInbound(inbound)
	}
	return result
}

func maskTree(value any) any {
	switch node := value.(type) {
	case map[string]any:
		for key, child := range node {
			if text, ok := child.(string); ok && slices.Contains(secretKeys, key) {
				node[key] = mask(text)
			} else {
				node[key] = maskTree(child)
			}
		}
	case []any:
		for index, child := range node {
			node[index] = maskTree(child)
		}
	}
	return value
}

func maskRouter(data []byte) []byte {
	var tree any
	if len(data) == 0 {
		return []byte("router configuration does not exist\n")
	} else if err := json.Unmarshal(data, &tree); err != nil {
		return []byte(fmt.Sprintf("failed to parse router configuration: %v\n", err))
	}
	return marshalReport(maskTree(tree))
}

func marshalReport(value any) []byte {
	buffer := bytes.Buffer{}
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(value); err != nil {
		return []byte(fmt.Sprintf("failed to encode report data: %v\n", err))
	}
	return buffer.Bytes()
}

func joinLines(lines []string) []byte {
	if len(lines) == 0 {
		return []byte{}
	}
	return []byte(strings.Join(lines, "\n") + "\n")
}

func describeLookup(label string, addresses []string, err error, elapsed time.Duration) string {
	if err != nil {
		return fmt.Sprintf("%v: %v", label, err)
	}
	return fmt.Sprintf("%v: %v (%v)", label, strings.Join(addresses, ", "),
		elapsed.Round(time.Millisecond))
}

func (server *Server) getReport(request *http.Request, current session) (any, error) {
	created := time.Now()
	buffer := bytes.Buffer{}
	archive := zip.NewWriter(&buffer)
	for _, file := range server.reportFiles(request.Context(), created) {
		header := &zip.FileHeader{Name: file.name, Method: zip.Deflate, Modified: created}
		if writer, err := archive.CreateHeader(header); err != nil {
			return nil, fmt.Errorf("failed to add file '%v' to report: %w", file.name, err)
		} else if _, err = writer.Write(file.data); err != nil {
			return nil, fmt.Errorf("failed to write file '%v' to report: %w", file.name, err)
		}
	}
	if err := archive.Close(); err != nil {
		return nil, fmt.Errorf("failed to close report: %w", err)
	}
	server.options.Logf("report created by '%v'", current.user.Name)
	return attachment{name: "proximity-report-" + created.Format("20060102-150405") + ".zip",
		kind: "application/zip", data: buffer.Bytes()}, nil
}

func (server *Server) reportFiles(ctx context.Context, created time.Time) []reportFile {
	snapshot := server.store.Snapshot()
	result := []reportFile{{name: "summary.txt", data: server.reportSummary(snapshot, created)},
		{name: "status.json", data: server.reportStatus(snapshot, created)},
		{name: "checks.txt", data: server.reportChecks(ctx)},
		{name: "config.json", data: marshalReport(maskConfig(snapshot))},
		{name: "router.json", data: maskRouter(server.mihomo.Current())},
		{name: "network.txt", data: server.reportNetwork(ctx)},
		{name: "host-files.txt", data: server.reportHostFiles()},
		{name: "storage.txt", data: server.reportStorage()},
		{name: "logs/system.log", data: joinLines(server.journal.snapshot())}}
	for _, outbound := range snapshot.Outbounds {
		result = append(result, reportFile{name: "logs/outbound-" +
			fileNamePattern.ReplaceAllString(outbound.ID, "-") + ".log",
			data: joinLines(server.manager.Log(outbound.ID))})
	}
	for _, inbound := range snapshot.Inbounds {
		result = append(result, reportFile{name: "logs/inbound-" +
			fileNamePattern.ReplaceAllString(inbound.ID, "-") + ".log",
			data: joinLines(server.manager.InboundLog(inbound.ID))})
	}
	return result
}

func (server *Server) reportSummary(snapshot config.Config, created time.Time) []byte {
	builder := strings.Builder{}
	write := func(format string, arguments ...any) {
		fmt.Fprintf(&builder, format+"\n", arguments...)
	}
	warnings, failure := server.problems()
	state, clock, problems := server.mihomo.State(), server.clock.Status(), server.store.Problems()
	links, inbounds := server.manager.Status(), server.manager.Inbounds()
	server.mutex.Lock()
	system, source := server.system, server.source
	server.mutex.Unlock()
	hostName, err := os.Hostname()
	if err != nil {
		hostName = err.Error()
	}
	write("Proximity report, created %v", created.Format(time.RFC3339))
	write("Version: %v (%v, %v/%v), host name: %v", server.options.Version, runtime.Version(),
		runtime.GOOS, runtime.GOARCH, hostName)
	write("Started: %v, up %v", server.started.Format(time.RFC3339),
		created.Sub(server.started).Round(time.Second))
	write("Host network: %v, capture in settings: %v, capture active: %v",
		server.options.HostNetwork, snapshot.Settings.Capture, server.capturing())
	write("Router: running %v, stopped by user %v, mihomo '%v', restarts %v, message '%v'",
		state.Running, state.Stopped, state.Version, state.Restarts, state.Message)
	write("Router failure: %v", cmp.Or(failure, "none"))
	write("Warnings (%v):", len(warnings))
	for _, warning := range warnings {
		write("  - %v", warning)
	}
	write("Configuration problems (%v):", len(problems.Items))
	for _, item := range problems.Items {
		write("  - %v '%v': %v", item.Kind, item.ID, item.Reason)
	}
	write("Default DNS servers: %v", cmp.Or(strings.Join(snapshot.Settings.DNS.Servers, ", "),
		"none, the resolver of the host answers"))
	if source != "" {
		write("DNS servers of the host: %v (from %v)", strings.Join(system, ", "), source)
	} else {
		write("DNS servers of the host: none (no usable server in %v)",
			strings.Join(server.options.Tools.ResolvConf, ", "))
	}
	write("Clock: %v, offset %v ms, %v", clock.State, clock.Offset, clock.Message)
	write("Outbounds (%v):", len(snapshot.Outbounds))
	for _, outbound := range snapshot.Outbounds {
		status := links[outbound.ID]
		write("  - '%v' %v, enabled %v: %v, latency %v ms, %v", outbound.ID, outbound.Type,
			outbound.Enabled, cmp.Or(status.State, link.StateDisabled), status.Latency,
			cmp.Or(status.Message, "no message"))
	}
	write("Inbounds (%v):", len(snapshot.Inbounds))
	for _, inbound := range snapshot.Inbounds {
		status := inbounds[inbound.ID]
		write("  - '%v' %v port %v, enabled %v: %v, clients %v, %v", inbound.ID, inbound.Type,
			inbound.Port, inbound.Enabled, cmp.Or(status.State, link.StateDisabled),
			len(status.Clients), cmp.Or(status.Message, "no message"))
	}
	write("Fallbacks: %v, routes: %v, users: %v", len(snapshot.Fallbacks), len(snapshot.Routes),
		len(snapshot.Users))
	return []byte(builder.String())
}

func (server *Server) reportStatus(snapshot config.Config, created time.Time) []byte {
	warnings, failure := server.problems()
	traffic, refused := server.tracker.Snapshot()
	server.mutex.Lock()
	system, source := server.system, server.source
	server.mutex.Unlock()
	return marshalReport(map[string]any{"created": created.Format(time.RFC3339),
		"version": server.options.Version, "started": server.started.Format(time.RFC3339),
		"host_network": server.options.HostNetwork, "capture": server.capturing(),
		"router": server.mihomo.State(), "failure": failure, "warnings": warnings,
		"problems": server.store.Problems(), "clock": server.clock.Status(),
		"dns": map[string]any{"host": system, "source": source,
			"files": server.options.Tools.ResolvConf, "settings": snapshot.Settings.DNS},
		"outbounds": server.manager.Status(), "inbounds": server.manager.Inbounds(),
		"traffic": traffic, "refused": refused})
}

func (server *Server) reportChecks(ctx context.Context) []byte {
	ctx, cancel := context.WithTimeout(ctx, reportTimeout)
	defer cancel()
	server.mutex.Lock()
	system := server.system
	server.mutex.Unlock()
	transport, err := server.probeTransport(config.TargetDirect)
	via := "through the router (DIRECT)"
	if err != nil {
		transport, via = tools.DirectTransport(), "from the container"
	}
	targets := []string{}
	for _, address := range router.SystemServers(router.Options{Capture: true,
		System: system}) {
		targets = append(targets, net.JoinHostPort(address, dnsPort))
	}
	lines, group := make([]string, len(targets)+2), sync.WaitGroup{}
	for index, target := range targets {
		group.Go(func() {
			started := time.Now()
			if err := tools.Ask(ctx, transport.Packet, target); err != nil {
				lines[index] = fmt.Sprintf("DNS server of the host %v %v: %v", target, via, err)
			} else {
				lines[index] = fmt.Sprintf("DNS server of the host %v %v: answers (%v)", target,
					via, time.Since(started).Round(time.Millisecond))
			}
		})
	}
	group.Go(func() {
		started := time.Now()
		if !server.mihomo.State().Running {
			lines[len(targets)] = "Resolver of the router, " + reportName + ": the router does not run"
		} else {
			addresses, err := server.mihomo.Resolve(ctx, reportName)
			lines[len(targets)] = describeLookup("Resolver of the router, "+reportName,
				addresses, err, time.Since(started))
		}
	})
	group.Go(func() {
		started := time.Now()
		addresses, err := link.SystemResolve(ctx, reportName)
		lines[len(targets)+1] = describeLookup("Resolver of the container, "+reportName,
			addresses, err, time.Since(started))
	})
	group.Wait()
	return joinLines(lines)
}

func (server *Server) reportNetwork(ctx context.Context) []byte {
	toolset := server.options.Tools
	commands := [][]string{{toolset.IP, "address", "show"}, {toolset.IP, "rule", "show"},
		{toolset.IP, "-6", "rule", "show"}, {toolset.IP, "route", "show", "table", "all"},
		{toolset.IP, "-6", "route", "show", "table", "all"}}
	for _, table := range []string{"filter", "nat", "mangle"} {
		commands = append(commands, []string{toolset.Iptables, "-w", "-t", table, "-S"},
			[]string{toolset.Ip6tables, "-w", "-t", table, "-S"})
	}
	commands = append(commands, []string{toolset.Ipset, "list", "-t"})
	builder := strings.Builder{}
	for _, command := range commands {
		if command[0] == "" {
			continue
		}
		ctx, cancel := context.WithTimeout(ctx, reportTimeout)
		output, err := exec.CommandContext(ctx, command[0], command[1:]...).CombinedOutput()
		cancel()
		fmt.Fprintf(&builder, "$ %v\n%s", strings.Join(command, " "), output)
		if err != nil {
			fmt.Fprintf(&builder, "failed to run '%v': %v\n", command[0], err)
		}
		builder.WriteString("\n")
	}
	return []byte(builder.String())
}

func (server *Server) reportHostFiles() []byte {
	paths := slices.Clone(server.options.Tools.ResolvConf)
	paths = append(paths, "/etc/hosts", server.options.Tools.Forwarding)
	builder, seen := strings.Builder{}, map[string]bool{}
	for _, path := range paths {
		if path == "" || seen[path] {
			continue
		}
		seen[path] = true
		if data, err := os.ReadFile(path); err != nil {
			fmt.Fprintf(&builder, "==> %v <==\nfailed to read file: %v\n\n", path, err)
		} else {
			fmt.Fprintf(&builder, "==> %v <==\n%s\n", path, data)
		}
	}
	return []byte(builder.String())
}

func (server *Server) reportStorage() []byte {
	builder := strings.Builder{}
	for _, root := range []string{server.options.ConfigPath, server.options.RunPath} {
		if root == "" {
			continue
		}
		_ = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				fmt.Fprintf(&builder, "failed to read '%v': %v\n", path, err)
			} else if info, err := entry.Info(); err != nil {
				fmt.Fprintf(&builder, "failed to read '%v': %v\n", path, err)
			} else if !entry.IsDir() {
				fmt.Fprintf(&builder, "%v %v %10d %v\n", info.Mode(),
					info.ModTime().Format(time.DateTime), info.Size(), path)
			}
			return nil
		})
	}
	return []byte(builder.String())
}
