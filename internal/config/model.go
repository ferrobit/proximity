package config

import (
	"encoding/base32"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"proximity/internal/rules"
	"proximity/internal/wgconf"
)

type Settings struct {
	MixedPort           int        `json:"mixed_port"`
	BindAddress         string     `json:"bind_address"`
	DefaultTarget       string     `json:"default_target"`
	LogLevel            string     `json:"log_level"`
	IPv6                bool       `json:"ipv6"`
	AnonymousDashboard  bool       `json:"anonymous_dashboard"`
	ConnectivityChecks  bool       `json:"connectivity_checks"`
	ProbeTarget         string     `json:"probe_target"`
	CheckInterval       int        `json:"check_interval"`
	Capture             bool       `json:"capture"`
	PingFilter          bool       `json:"ping_filter"`
	UnreachableLimit    int        `json:"unreachable_limit"`
	UnreachableLifetime int        `json:"unreachable_lifetime"`
	Autostart           bool       `json:"autostart"`
	LogLines            int        `json:"log_lines"`
	VerboseLogLines     int        `json:"verbose_log_lines"`
	ClearLogOnRestart   bool       `json:"clear_log_on_restart"`
	TimeManual          bool       `json:"time_manual"`
	TimeServers         []string   `json:"time_servers"`
	TimeTolerance       int        `json:"time_tolerance"`
	TimeInterval        int        `json:"time_interval"`
	TimeWait            int        `json:"time_wait"`
	TimeCheckOff        bool       `json:"time_check_off"`
	DNS                 DNSOptions `json:"dns"`
}

type User struct {
	Name         string `json:"name"`
	Role         string `json:"role"`
	PasswordHash string `json:"password_hash"`
	Epoch        int    `json:"epoch"`
}

type HostOptions struct {
	Mode           string `json:"mode"`
	Interface      string `json:"interface"`
	Gateway        string `json:"gateway"`
	LegacyAttempts int    `json:"attempts,omitempty"`
	LegacyTimeout  int    `json:"reconnect_timeout,omitempty"`
}

type Socks5Options struct {
	Server         string `json:"server"`
	Port           int    `json:"port"`
	Username       string `json:"username"`
	Password       string `json:"password"`
	TLS            bool   `json:"tls"`
	SkipCertVerify bool   `json:"skip_cert_verify"`
	UDP            bool   `json:"udp"`
}

type HTTPOptions struct {
	Server         string `json:"server"`
	Port           int    `json:"port"`
	Single         bool   `json:"single"`
	HTTPSServer    string `json:"https_server"`
	HTTPSPort      int    `json:"https_port"`
	FTPServer      string `json:"ftp_server"`
	FTPPort        int    `json:"ftp_port"`
	Username       string `json:"username"`
	Password       string `json:"password"`
	TLS            bool   `json:"tls"`
	SkipCertVerify bool   `json:"skip_cert_verify"`
}

type Hysteria2Options struct {
	Server         string `json:"server"`
	Port           int    `json:"port"`
	Ports          string `json:"ports"`
	HopInterval    int    `json:"hop_interval"`
	Password       string `json:"password"`
	Obfs           string `json:"obfs"`
	ObfsPassword   string `json:"obfs_password"`
	SNI            string `json:"sni"`
	SkipCertVerify bool   `json:"skip_cert_verify"`
	Up             int    `json:"up"`
	Down           int    `json:"down"`
}

type SSHOptions struct {
	Server               string `json:"server"`
	Port                 int    `json:"port"`
	Username             string `json:"username"`
	Password             string `json:"password"`
	PrivateKey           string `json:"private_key"`
	PrivateKeyPassphrase string `json:"private_key_passphrase"`
	HostKey              string `json:"host_key"`
}

type OpenVPNOptions struct {
	Config      string `json:"config"`
	Username    string `json:"username"`
	Password    string `json:"password"`
	OTPKey      string `json:"otp_key"`
	OTPMode     string `json:"otp_mode"`
	KeyPassword string `json:"key_password"`
	UseDNS      bool   `json:"use_dns"`
	UseRoutes   bool   `json:"use_routes"`
}

type WireGuardOptions struct {
	Config string `json:"config"`
	UseDNS bool   `json:"use_dns"`
}

type AmneziaWGOptions struct {
	Config    string `json:"config"`
	UseDNS    bool   `json:"use_dns"`
	UseRoutes bool   `json:"use_routes"`
}

type Monitoring struct {
	Enabled        bool   `json:"enabled"`
	Interval       int    `json:"interval"`
	Timeout        int    `json:"timeout"`
	Retries        int    `json:"retries"`
	LegacyDelay    int    `json:"reconnect_delay,omitempty"`
	LegacyAttempts int    `json:"reconnect_attempts,omitempty"`
	Target         string `json:"target"`
}

type Recovery struct {
	Enabled  bool `json:"enabled"`
	Delay    int  `json:"delay"`
	Attempts int  `json:"attempts"`
}

type Outbound struct {
	ID               string            `json:"id"`
	Type             string            `json:"type"`
	Enabled          bool              `json:"enabled"`
	Autostart        bool              `json:"autostart"`
	Attempts         int               `json:"attempts"`
	ReconnectTimeout int               `json:"reconnect_timeout"`
	Statistics       bool              `json:"statistics"`
	Verbose          bool              `json:"verbose"`
	Slot             int               `json:"slot"`
	Host             *HostOptions      `json:"host,omitempty"`
	Socks5           *Socks5Options    `json:"socks5,omitempty"`
	HTTP             *HTTPOptions      `json:"http,omitempty"`
	Hysteria2        *Hysteria2Options `json:"hysteria2,omitempty"`
	SSH              *SSHOptions       `json:"ssh,omitempty"`
	OpenVPN          *OpenVPNOptions   `json:"openvpn,omitempty"`
	WireGuard        *WireGuardOptions `json:"wireguard,omitempty"`
	AmneziaWG        *AmneziaWGOptions `json:"amneziawg,omitempty"`
	Static           *StaticOptions    `json:"static,omitempty"`
	Monitoring       *Monitoring       `json:"monitoring,omitempty"`
	Recovery         *Recovery         `json:"recovery,omitempty"`
	DNS              DNSOptions        `json:"dns"`
}

type Fallback struct {
	ID          string   `json:"id"`
	Enabled     bool     `json:"enabled"`
	Outbounds   []string `json:"outbounds"`
	HealthCheck bool     `json:"health_check"`
	URL         string   `json:"url"`
	Interval    int      `json:"interval"`
	Legacy      []string `json:"endpoints,omitempty"`
}

type Route struct {
	Key       string   `json:"key"`
	ID        string   `json:"id"`
	Directive string   `json:"directive"`
	Target    string   `json:"target"`
	Params    []string `json:"params"`
	Enabled   bool     `json:"enabled"`
	Provided  string   `json:"provided,omitempty"`
	Off       bool     `json:"off,omitempty"`
}

type Config struct {
	Version   int        `json:"version"`
	Secret    string     `json:"secret"`
	Settings  Settings   `json:"settings"`
	Users     []User     `json:"users"`
	Outbounds []Outbound `json:"outbounds"`
	Fallbacks []Fallback `json:"fallbacks"`
	Routes    []Route    `json:"routes"`
	Inbounds  []Inbound  `json:"inbounds"`
	Legacy
}

type Legacy struct {
	Endpoints []Outbound `json:"endpoints,omitempty"`
	Filters   []Route    `json:"filters,omitempty"`
}

const (
	TypeHost      = "host"
	TypeSocks5    = "socks5"
	TypeHTTP      = "http"
	TypeHysteria2 = "hysteria2"
	TypeSSH       = "ssh"
	TypeOpenVPN   = "openvpn"
	TypeWireGuard = "wireguard"
	TypeAmneziaWG = "amneziawg"
	TypeStatic    = "static"
)

const (
	RoleAdministrator = "administrator"
	RoleOperator      = "operator"
	RoleUser          = "user"
	RoleAnonymous     = "anonymous"
)

const (
	TargetDirect = "DIRECT"
	TargetReject = "REJECT"
)

const (
	HostDefault   = "default"
	HostInterface = "interface"
)

const ObfsSalamander = "salamander"

const (
	OTPChallenge = "challenge"
	OTPAppend    = "append"
)

const currentVersion = 11
const inboundVersion = 4
const autostartVersion = 5
const serviceVersion = 6
const attemptsVersion = 7
const routesVersion = 8
const pingVersion = 9
const clearLogVersion = 11
const maxSlot = 9999
const defaultAttempts = 3
const defaultReconnectTimeout = 10
const maxAttempts = 100
const maxTimeout = 3600
const defaultRecoveryDelay = 60
const maxRecoveryDelay = 24 * 60 * 60
const maxRecoveries = 1000
const providedPrefix = "Routes of "
const defaultHealthURL = "https://www.gstatic.com/generate_204"
const defaultProbeTarget = "1.1.1.1:443"
const defaultUnreachableLimit = 100
const defaultUnreachableLifetime = 24 * 60 * 60
const maxUnreachableLimit = 10000
const minUnreachableLifetime = 60
const maxUnreachableLifetime = 365 * 24 * 60 * 60
const DefaultLogLines = 300
const DefaultVerboseLogLines = 3000
const minLogLines = 10
const maxLogLines = 100000
const defaultTimeTolerance = 1
const defaultTimeInterval = 60 * 60
const defaultTimeWait = 60
const maxTimeServers = 10
const maxHopInterval = 3600
const minHopInterval = 5
const maxBandwidth = 100000
const defaultSSHPort = 22

var typeLabels = map[string]string{TypeHost: "HOST", TypeSocks5: "SOCKS5", TypeHTTP: "HTTP",
	TypeHysteria2: "Hysteria2", TypeSSH: "SSH", TypeOpenVPN: "OpenVPN", TypeWireGuard: "WireGuard",
	TypeAmneziaWG: "AmneziaWG", TypeStatic: "Static"}
var reservedTargets = []string{TargetDirect, TargetReject, "REJECT-DROP", "PASS", "COMPATIBLE",
	"GLOBAL"}
var logLevels = []string{"silent", "error", "warning", "info", "debug"}
var defaultTimeServers = []string{"time.cloudflare.com", "time.google.com", "pool.ntp.org"}
var identifierPattern = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9 _.-]{0,46}[A-Za-z0-9_.-])?$`)
var userPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]{0,31}$`)
var hostPattern = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$`)
var interfacePattern = regexp.MustCompile(`^[A-Za-z0-9_.@-]{1,15}$`)
var portsPattern = regexp.MustCompile(`^[0-9]+(-[0-9]+)?(,[0-9]+(-[0-9]+)?)*$`)

func Default() Config {
	return Config{Version: currentVersion, Settings: Settings{MixedPort: 7899, BindAddress: "*",
		DefaultTarget: TargetDirect, LogLevel: "warning", AnonymousDashboard: true,
		ConnectivityChecks: true, ProbeTarget: defaultProbeTarget, CheckInterval: 30,
		Capture: true, PingFilter: true, UnreachableLimit: defaultUnreachableLimit,
		UnreachableLifetime: defaultUnreachableLifetime, Autostart: true,
		LogLines: DefaultLogLines, VerboseLogLines: DefaultVerboseLogLines, ClearLogOnRestart: true,
		TimeServers: slices.Clone(defaultTimeServers), TimeTolerance: defaultTimeTolerance,
		TimeInterval: defaultTimeInterval, TimeWait: defaultTimeWait,
		DNS: DNSOptions{Servers: []string{}, Exit: ViaHost}}, Users: []User{},
		Outbounds: []Outbound{}, Fallbacks: []Fallback{}, Routes: []Route{},
		Inbounds: []Inbound{}}
}

func TypeLabel(kind string) string {
	return typeLabels[kind]
}

func IsRole(role string) bool {
	return role == RoleAdministrator || role == RoleOperator || role == RoleUser
}

func validateIdentifier(id string) error {
	if !identifierPattern.MatchString(id) {
		return fmt.Errorf("invalid ID '%v'", id)
	}
	for _, reserved := range reservedTargets {
		if strings.EqualFold(reserved, id) {
			return fmt.Errorf("reserved ID '%v'", id)
		}
	}
	return nil
}

func validateServer(server string, port int) error {
	if _, err := netip.ParseAddr(server); err != nil && !hostPattern.MatchString(server) {
		return fmt.Errorf("invalid server address '%v'", server)
	} else if port < 1 || port > 65535 {
		return fmt.Errorf("invalid port (%v)", port)
	}
	return nil
}

func validateRange(name string, value int, low int, high int) error {
	if value < low || value > high {
		return fmt.Errorf("invalid %v (%v), expected %v..%v", name, value, low, high)
	}
	return nil
}

func validateAttempts(attempts int, timeout int) error {
	if err := validateRange("connection attempts", attempts, 1, maxAttempts); err != nil {
		return err
	} else if err = validateRange("reconnection timeout", timeout, 1, maxTimeout); err != nil {
		return err
	}
	return nil
}

func normalizeRecovery(recovery *Recovery) *Recovery {
	if recovery == nil {
		return &Recovery{Enabled: true, Delay: defaultRecoveryDelay}
	} else if recovery.Delay == 0 {
		recovery.Delay = defaultRecoveryDelay
	}
	return recovery
}

func validateHostPort(target string) error {
	if address, err := url.Parse("tcp://" + target); err != nil {
		return fmt.Errorf("cannot parse %q as host:port: %w", target, err)
	} else if address.Hostname() == "" || address.Port() == "" || address.Path != "" {
		return fmt.Errorf("invalid host:port '%v'", target)
	}
	return nil
}

func (settings *Settings) normalize() {
	if settings.UnreachableLimit == 0 {
		settings.UnreachableLimit = defaultUnreachableLimit
	}
	if settings.UnreachableLifetime == 0 {
		settings.UnreachableLifetime = defaultUnreachableLifetime
	}
	if settings.LogLines == 0 {
		settings.LogLines = DefaultLogLines
	}
	if settings.VerboseLogLines == 0 {
		settings.VerboseLogLines = DefaultVerboseLogLines
	}
	if len(settings.TimeServers) == 0 {
		settings.TimeServers = slices.Clone(defaultTimeServers)
	}
	if settings.TimeTolerance == 0 {
		settings.TimeTolerance = defaultTimeTolerance
	}
	if settings.TimeInterval == 0 {
		settings.TimeInterval = defaultTimeInterval
	}
	if settings.TimeWait == 0 {
		settings.TimeWait = defaultTimeWait
	}
	if settings.DNS.normalize(); settings.DNS.Exit == "" {
		settings.DNS.Exit = ViaHost
	}
}

func (settings Settings) TimeSync() ([]string, int, int) {
	if !settings.TimeManual {
		return slices.Clone(defaultTimeServers), defaultTimeTolerance, defaultTimeInterval
	}
	return slices.Clone(settings.TimeServers), settings.TimeTolerance, settings.TimeInterval
}

func validateTimeServer(server string) error {
	host, port, err := net.SplitHostPort(server)
	if err != nil {
		host, port = server, "123"
	}
	if number, err := strconv.Atoi(port); err != nil || number < 1 || number > 65535 {
		return fmt.Errorf("invalid port of time server '%v'", server)
	} else if _, err = netip.ParseAddr(host); err != nil && !hostPattern.MatchString(host) {
		return fmt.Errorf("invalid time server '%v'", server)
	}
	return nil
}

func (settings *Settings) validate(config *Config) error {
	found := false
	for _, level := range logLevels {
		found = found || level == settings.LogLevel
	}
	if !found {
		return fmt.Errorf("unexpected log level '%v'", settings.LogLevel)
	} else if err := validateRange("proxy port", settings.MixedPort, 1, 65535); err != nil {
		return err
	} else if err = validateRange("check interval", settings.CheckInterval, 5, 3600); err != nil {
		return err
	} else if err = validateHostPort(settings.ProbeTarget); err != nil {
		return fmt.Errorf("failed to check probe target: %w", err)
	} else if err = validateRange("number of unreachable routes", settings.UnreachableLimit, 1,
		maxUnreachableLimit); err != nil {
		return err
	} else if err = validateRange("lifetime of unreachable routes", settings.UnreachableLifetime,
		minUnreachableLifetime, maxUnreachableLifetime); err != nil {
		return err
	} else if err = validateRange("number of log lines", settings.LogLines, minLogLines,
		maxLogLines); err != nil {
		return err
	} else if err = validateRange("number of verbose log lines", settings.VerboseLogLines,
		minLogLines, maxLogLines); err != nil {
		return err
	} else if err = validateRange("number of time servers", len(settings.TimeServers), 1,
		maxTimeServers); err != nil {
		return err
	} else if err = validateRange("time tolerance", settings.TimeTolerance, 1, 600); err != nil {
		return err
	} else if err = validateRange("time check interval", settings.TimeInterval, 60,
		24*60*60); err != nil {
		return err
	} else if err = validateRange("time synchronization wait", settings.TimeWait, 5,
		600); err != nil {
		return err
	} else if !config.TargetExists(settings.DefaultTarget) {
		return fmt.Errorf("default target '%v' does not exist", settings.DefaultTarget)
	}
	if _, err := netip.ParseAddr(settings.BindAddress); err != nil && settings.BindAddress != "*" {
		return fmt.Errorf("invalid bind address '%v'", settings.BindAddress)
	}
	for _, server := range settings.TimeServers {
		if err := validateTimeServer(server); err != nil {
			return err
		}
	}
	return settings.DNS.validate()
}

func (user *User) validate() error {
	if !userPattern.MatchString(user.Name) {
		return fmt.Errorf("invalid user name '%v'", user.Name)
	} else if !IsRole(user.Role) {
		return fmt.Errorf("unexpected role '%v'", user.Role)
	} else if user.PasswordHash == "" {
		return fmt.Errorf("password of '%v' does not exist", user.Name)
	}
	return nil
}

func (outbound *Outbound) normalize() {
	outbound.ID = strings.TrimSpace(outbound.ID)
	if outbound.DNS.normalize(); outbound.DNS.Exit == outbound.ID {
		outbound.DNS.Exit = ""
	}
	if outbound.Type != TypeHost {
		outbound.Host = nil
	} else if outbound.Host == nil {
		outbound.Host = &HostOptions{Mode: HostDefault}
	}
	if outbound.Attempts == 0 {
		outbound.Attempts = defaultAttempts
	}
	if outbound.ReconnectTimeout == 0 {
		outbound.ReconnectTimeout = defaultReconnectTimeout
	}
	if outbound.Host != nil {
		outbound.Host.LegacyAttempts, outbound.Host.LegacyTimeout = 0, 0
	}
	outbound.Recovery = normalizeRecovery(outbound.Recovery)
	if outbound.Type != TypeSocks5 {
		outbound.Socks5 = nil
	} else if outbound.Socks5 == nil {
		outbound.Socks5 = &Socks5Options{}
	}
	if outbound.Type != TypeHTTP {
		outbound.HTTP = nil
	} else if outbound.HTTP == nil {
		outbound.HTTP = &HTTPOptions{}
	}
	if outbound.Type != TypeHysteria2 {
		outbound.Hysteria2 = nil
	} else if outbound.Hysteria2 == nil {
		outbound.Hysteria2 = &Hysteria2Options{}
	}
	if outbound.Hysteria2 != nil {
		outbound.Hysteria2.normalize()
	}
	if outbound.Type != TypeSSH {
		outbound.SSH = nil
	} else if outbound.SSH == nil {
		outbound.SSH = &SSHOptions{}
	}
	if outbound.SSH != nil {
		outbound.SSH.normalize()
	}
	if outbound.Type != TypeOpenVPN {
		outbound.OpenVPN = nil
	} else if outbound.OpenVPN == nil {
		outbound.OpenVPN = &OpenVPNOptions{}
	}
	if outbound.Type != TypeWireGuard {
		outbound.WireGuard = nil
	} else if outbound.WireGuard == nil {
		outbound.WireGuard = &WireGuardOptions{UseDNS: true}
	}
	if outbound.Type != TypeAmneziaWG {
		outbound.AmneziaWG = nil
	} else if outbound.AmneziaWG == nil {
		outbound.AmneziaWG = &AmneziaWGOptions{}
	}
	if outbound.Type != TypeStatic {
		outbound.Static = nil
	} else if outbound.Static == nil {
		outbound.Static = &StaticOptions{}
	}
	if outbound.Static != nil {
		outbound.Static.normalize()
	}
	if !outbound.IsTunnel() {
		outbound.Monitoring = nil
	} else if outbound.Monitoring == nil {
		outbound.Monitoring = &Monitoring{Interval: 30, Timeout: 5, Retries: 3}
	}
	if outbound.Monitoring != nil {
		outbound.Monitoring.LegacyDelay, outbound.Monitoring.LegacyAttempts = 0, 0
	}
	if outbound.Monitoring != nil && strings.TrimSpace(outbound.Monitoring.Target) == "" {
		outbound.Monitoring.Target = defaultProbeTarget
	}
	if outbound.OpenVPN != nil {
		outbound.OpenVPN.OTPKey = strings.ToUpper(strings.NewReplacer(" ", "", "-", "", "=", "").
			Replace(outbound.OpenVPN.OTPKey))
		if outbound.OpenVPN.OTPMode == "" {
			outbound.OpenVPN.OTPMode = OTPChallenge
		}
	}
}

func (outbound *Outbound) IsTunnel() bool {
	return outbound.Type == TypeOpenVPN || outbound.Type == TypeAmneziaWG
}

// NOTE: A far proxy server may accept a connection before it reaches the target.
func (outbound *Outbound) IsProxy() bool {
	return outbound.Type == TypeSocks5 || outbound.Type == TypeHTTP ||
		outbound.Type == TypeHysteria2
}

func (outbound *Outbound) UsesRoutes() bool {
	return (outbound.OpenVPN != nil && outbound.OpenVPN.UseRoutes) ||
		(outbound.AmneziaWG != nil && outbound.AmneziaWG.UseRoutes)
}

func (outbound *Outbound) IsSplit() bool {
	return outbound.HTTP != nil && !outbound.HTTP.Single &&
		(outbound.HTTP.HTTPSServer != "" || outbound.HTTP.FTPServer != "")
}

func (outbound *Outbound) validate() error {
	if err := validateIdentifier(outbound.ID); err != nil {
		return err
	} else if err = validateRange("slot", outbound.Slot, 1, maxSlot); err != nil {
		return err
	} else if err = validateAttempts(outbound.Attempts, outbound.ReconnectTimeout); err != nil {
		return err
	} else if err = outbound.Recovery.validate(); err != nil {
		return err
	} else if err = outbound.DNS.validate(); err != nil {
		return err
	}
	switch outbound.Type {
	case TypeHost:
		return outbound.Host.validate()
	case TypeSocks5:
		return validateServer(outbound.Socks5.Server, outbound.Socks5.Port)
	case TypeHTTP:
		return outbound.HTTP.validate()
	case TypeHysteria2:
		return outbound.Hysteria2.validate()
	case TypeSSH:
		return outbound.SSH.validate()
	case TypeOpenVPN:
		if err := outbound.OpenVPN.validate(); err != nil {
			return err
		}
		return outbound.Monitoring.validate()
	case TypeWireGuard:
		_, err := outbound.WireGuard.Setup()
		return err
	case TypeAmneziaWG:
		if _, err := wgconf.Parse(outbound.AmneziaWG.Config); err != nil {
			return fmt.Errorf("failed to check AmneziaWG configuration: %w", err)
		}
		return outbound.Monitoring.validate()
	case TypeStatic:
		return outbound.Static.validate()
	default:
		return fmt.Errorf("unexpected outbound type '%v'", outbound.Type)
	}
}

func (host *HostOptions) validate() error {
	if host.Mode == HostDefault {
		return nil
	} else if host.Mode != HostInterface {
		return fmt.Errorf("unexpected host mode '%v'", host.Mode)
	} else if !interfacePattern.MatchString(host.Interface) {
		return fmt.Errorf("invalid interface name '%v'", host.Interface)
	} else if host.Gateway == "" {
		return nil
	}
	if _, err := netip.ParseAddr(host.Gateway); err != nil {
		return fmt.Errorf("cannot parse %q as gateway: %w", host.Gateway, err)
	}
	return nil
}

func (proxy *HTTPOptions) validate() error {
	if err := validateServer(proxy.Server, proxy.Port); err != nil {
		return err
	} else if proxy.Single {
		return nil
	}
	if proxy.HTTPSServer != "" {
		if err := validateServer(proxy.HTTPSServer, proxy.HTTPSPort); err != nil {
			return fmt.Errorf("failed to check HTTPS proxy: %w", err)
		}
	}
	if proxy.FTPServer != "" {
		if err := validateServer(proxy.FTPServer, proxy.FTPPort); err != nil {
			return fmt.Errorf("failed to check FTP proxy: %w", err)
		}
	}
	return nil
}

// NOTE: With a port range (port hopping) mihomo ignores port, but still wants it: the first port
// of the range stands there when none is given.
func (proxy *Hysteria2Options) normalize() {
	proxy.Server, proxy.SNI = strings.TrimSpace(proxy.Server), strings.TrimSpace(proxy.SNI)
	proxy.Ports = strings.NewReplacer(" ", "", "\t", "").Replace(proxy.Ports)
	proxy.Obfs = strings.ToLower(strings.TrimSpace(proxy.Obfs))
	if proxy.Obfs == "" {
		proxy.ObfsPassword = ""
	}
	if proxy.Ports == "" {
		proxy.HopInterval = 0
	} else if ranges, err := parsePorts(proxy.Ports); err == nil && proxy.Port == 0 {
		proxy.Port = ranges[0][0]
	}
}

func (proxy *Hysteria2Options) validate() error {
	if proxy.Ports != "" {
		if _, err := parsePorts(proxy.Ports); err != nil {
			return err
		}
	}
	if err := validateServer(proxy.Server, proxy.Port); err != nil {
		return err
	} else if proxy.Password == "" {
		return errors.New("Hysteria2 password does not exist")
	} else if proxy.Obfs != "" && proxy.Obfs != ObfsSalamander {
		return fmt.Errorf("unexpected obfuscation '%v'", proxy.Obfs)
	} else if proxy.Obfs != "" && proxy.ObfsPassword == "" {
		return errors.New("obfuscation password does not exist")
	} else if proxy.SNI != "" && !hostPattern.MatchString(proxy.SNI) {
		return fmt.Errorf("invalid server name '%v'", proxy.SNI)
	} else if err = validateRange("upload speed", proxy.Up, 0, maxBandwidth); err != nil {
		return err
	} else if err = validateRange("download speed", proxy.Down, 0, maxBandwidth); err != nil {
		return err
	} else if proxy.HopInterval != 0 {
		return validateRange("hop interval", proxy.HopInterval, minHopInterval, maxHopInterval)
	}
	return nil
}

// NOTE: A port list of Hysteria2: "443", "20000-30000", "443,20000-30000".
func parsePorts(text string) ([][2]int, error) {
	if !portsPattern.MatchString(text) {
		return nil, fmt.Errorf("invalid port range '%v'", text)
	}
	result := [][2]int{}
	for item := range strings.SplitSeq(text, ",") {
		low, high, found := strings.Cut(item, "-")
		if !found {
			high = low
		}
		first, _ := strconv.Atoi(low)
		last, _ := strconv.Atoi(high)
		if first < 1 || last > 65535 || first > last {
			return nil, fmt.Errorf("invalid port range '%v'", text)
		}
		result = append(result, [2]int{first, last})
	}
	return result, nil
}

// FirstPort is the port a check of the server knocks at: the first of the range, if any.
func (proxy *Hysteria2Options) FirstPort() int {
	if ranges, err := parsePorts(proxy.Ports); err == nil {
		return ranges[0][0]
	}
	return proxy.Port
}

// NOTE: The DNS servers of a tunnel are used unless switched off: an outbound added through
// the API or a backup without the field gets them, as the dialog does.
func (options *OpenVPNOptions) UnmarshalJSON(data []byte) error {
	type plain OpenVPNOptions
	result := plain{UseDNS: true}
	if err := json.Unmarshal(data, &result); err != nil {
		return fmt.Errorf("failed to decode OpenVPN options: %w", err)
	}
	*options = OpenVPNOptions(result)
	return nil
}

func (options *OpenVPNOptions) validate() error {
	text := "\n" + strings.ReplaceAll(options.Config, "\r", "")
	if !strings.Contains(text, "\nremote ") && !strings.Contains(text, "\nremote\t") {
		return errors.New("OpenVPN configuration has no 'remote' directive")
	} else if options.OTPMode != OTPChallenge && options.OTPMode != OTPAppend {
		return fmt.Errorf("unexpected OTP mode '%v'", options.OTPMode)
	} else if options.OTPKey == "" {
		return nil
	}
	padding := strings.Repeat("=", (8-len(options.OTPKey)%8)%8)
	if _, err := base32.StdEncoding.DecodeString(options.OTPKey + padding); err != nil {
		return fmt.Errorf("failed to decode OTP key: %w", err)
	}
	return nil
}

func (options *AmneziaWGOptions) UnmarshalJSON(data []byte) error {
	type plain AmneziaWGOptions
	result := plain{UseDNS: true}
	if err := json.Unmarshal(data, &result); err != nil {
		return fmt.Errorf("failed to decode AmneziaWG options: %w", err)
	}
	*options = AmneziaWGOptions(result)
	return nil
}

func (options *WireGuardOptions) UnmarshalJSON(data []byte) error {
	type plain WireGuardOptions
	result := plain{UseDNS: true}
	if err := json.Unmarshal(data, &result); err != nil {
		return fmt.Errorf("failed to decode WireGuard options: %w", err)
	}
	*options = WireGuardOptions(result)
	return nil
}

func (recovery *Recovery) validate() error {
	if err := validateRange("recovery delay", recovery.Delay, 1, maxRecoveryDelay); err != nil {
		return err
	}
	return validateRange("recovery attempts", recovery.Attempts, 0, maxRecoveries)
}

func (monitoring *Monitoring) validate() error {
	if err := validateRange("monitoring interval", monitoring.Interval, 5, 3600); err != nil {
		return err
	} else if err = validateRange("monitoring timeout", monitoring.Timeout, 1, 60); err != nil {
		return err
	} else if err = validateRange("monitoring retries", monitoring.Retries, 1, 20); err != nil {
		return err
	} else if err = validateHostPort(monitoring.Target); err != nil {
		return fmt.Errorf("failed to check monitoring target: %w", err)
	}
	return nil
}

func (fallback *Fallback) normalize() {
	fallback.ID = strings.TrimSpace(fallback.ID)
	if fallback.URL = strings.TrimSpace(fallback.URL); fallback.URL == "" {
		fallback.URL = defaultHealthURL
	}
	if fallback.Interval == 0 {
		fallback.Interval = 60
	}
	if fallback.Outbounds == nil {
		fallback.Outbounds = []string{}
	}
}

func (fallback *Fallback) validate(config *Config) error {
	if err := validateIdentifier(fallback.ID); err != nil {
		return err
	} else if err = validateRange("check interval", fallback.Interval, 10, 3600); err != nil {
		return err
	} else if address, err := url.Parse(fallback.URL); err != nil {
		return fmt.Errorf("cannot parse %q as URL: %w", fallback.URL, err)
	} else if address.Host == "" || (address.Scheme != "http" && address.Scheme != "https") {
		return fmt.Errorf("invalid check URL '%v'", fallback.URL)
	}
	for index, id := range fallback.Outbounds {
		if id != TargetDirect && id != TargetReject && config.findOutbound(id) < 0 {
			return fmt.Errorf("outbound '%v' does not exist", id)
		}
		for _, other := range fallback.Outbounds[:index] {
			if other == id {
				return fmt.Errorf("duplicate outbound '%v'", id)
			}
		}
	}
	return nil
}

func (route *Route) normalize() {
	route.ID = strings.TrimSpace(route.ID)
	params := []string{}
	for _, line := range route.Params {
		if line = strings.TrimSpace(line); line != "" {
			params = append(params, line)
		}
	}
	route.Params = params
}

func (route *Route) validate() error {
	if route.ID == "" || len(route.ID) > 64 {
		return fmt.Errorf("invalid route ID length (%v)", len(route.ID))
	} else if _, err := rules.Parse(route.Directive, route.Params); err != nil {
		return fmt.Errorf("failed to check rule parameters: %w", err)
	}
	return nil
}
