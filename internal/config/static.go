package config

import (
	"fmt"
	"net"
	"net/http"
	"path"
	"regexp"
	"slices"
	"strings"

	"proximity/internal/rules"
)

// NOTE: A static site answers its hosts with files kept by Proximity. Its routes are provided:
// a DOMAIN-WILDCARD route of its hosts stands at the top of the list from the start, the user
// moves it or switches it off. Without HTTPS a TLS handshake is refused, so a browser that
// tries https:// first falls back to http://.
type Static struct {
	ID      string       `json:"id"`
	Enabled bool         `json:"enabled"`
	HTTPS   bool         `json:"https"`
	Hosts   []string     `json:"hosts"`
	Files   []StaticFile `json:"files"`
}

// NOTE: A file body lives outside proximity.json, in the content store of the configuration
// folder, named by the SHA-256 of the body: the list of sites that the UI reads every few
// seconds stays small. Path "*" answers every path that no other file of the site has.
type StaticFile struct {
	Path   string `json:"path"`
	Type   string `json:"type"`
	Status int    `json:"status"`
	Hash   string `json:"hash"`
	Size   int64  `json:"size"`
}

// NOTE: Before version 12 static sites were an outbound type with a list of sites.
type StaticOptions struct {
	Sites []StaticSite `json:"sites"`
}

type StaticSite struct {
	Hosts []string     `json:"hosts"`
	Files []StaticFile `json:"files"`
}

const StaticAnyHost = "*"
const StaticAnyPath = "*"
const typeStatic = "static"
const maxStatics = 100
const maxStaticFiles = 10000

var staticHashPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)
var staticHostPattern = regexp.MustCompile(`^(\*\.)?[a-z0-9_]([a-z0-9_.-]{0,251}[a-z0-9_])?$`)

func IsStaticHash(hash string) bool {
	return staticHashPattern.MatchString(hash)
}

// NOTE: A host is written as in a browser: the scheme, a port and a trailing dot are dropped,
// so "https://Example.com:8443/" and "example.com" are the same site.
func NormalizeStaticHost(host string) string {
	host = strings.ToLower(strings.TrimSpace(host))
	if _, rest, found := strings.Cut(host, "://"); found {
		host = rest
	}
	host, _, _ = strings.Cut(host, "/")
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	return strings.TrimSuffix(strings.Trim(host, "[]"), ".")
}

func NormalizeStaticPath(name string) string {
	if name = strings.TrimSpace(name); name == StaticAnyPath || name == "" {
		return name
	}
	trailing := strings.HasSuffix(name, "/")
	if name = path.Clean("/" + name); trailing && name != "/" {
		name += "/"
	}
	return name
}

func (config *Config) AddStatic(static Static) (Static, error) {
	if static.normalize(); static.ID == "" {
		static.ID = config.NextID("Site")
	}
	if config.TargetExists(static.ID) {
		return Static{}, fmt.Errorf("ID '%v' already exists", static.ID)
	} else if len(config.Statics) >= maxStatics {
		return Static{}, fmt.Errorf("too many sites, expected up to %v", maxStatics)
	}
	config.Statics = append(config.Statics, static)
	if err := config.checkStatics(); err != nil {
		config.Statics = config.Statics[:len(config.Statics)-1]
		return Static{}, err
	}
	return static, config.provideStatic(static.ID)
}

func (config *Config) UpdateStatic(id string, static Static) error {
	index := config.findStatic(id)
	if index < 0 {
		return fmt.Errorf("site '%v' does not exist", id)
	}
	if static.normalize(); static.ID == "" {
		static.ID = id
	}
	if static.ID != id && config.TargetExists(static.ID) {
		return fmt.Errorf("ID '%v' already exists", static.ID)
	}
	current := config.Statics[index]
	if config.Statics[index] = static; static.ID != id {
		config.renameTarget(id, static.ID)
	}
	if err := config.checkStatics(); err != nil {
		config.Statics[index] = current
		config.renameTarget(static.ID, id)
		return err
	}
	return config.provideStatic(static.ID)
}

func (config *Config) RemoveStatic(id string) error {
	index := config.findStatic(id)
	if index < 0 {
		return fmt.Errorf("site '%v' does not exist", id)
	}
	config.Statics = slices.Delete(config.Statics, index, index+1)
	config.Routes = slices.DeleteFunc(config.Routes, func(route Route) bool {
		return route.Provided == id
	})
	if config.Settings.DefaultTarget == id {
		config.Settings.DefaultTarget = TargetDirect
	}
	return nil
}

func (config *Config) MoveStatic(id string, delta int) error {
	return moveItem(config.Statics, config.findStatic(id), delta)
}

func (config *Config) FindStatic(id string) (Static, bool) {
	if index := config.findStatic(id); index >= 0 {
		return config.Statics[index], true
	}
	return Static{}, false
}

// NOTE: Hashes of every file body the configuration refers to, for the clean-up of the
// content store and for the backup.
func (config *Config) StaticHashes() []string {
	result := []string{}
	for _, static := range config.Statics {
		for _, file := range static.Files {
			if !slices.Contains(result, file.Hash) {
				result = append(result, file.Hash)
			}
		}
	}
	return result
}

func (config *Config) findStatic(id string) int {
	return slices.IndexFunc(config.Statics, func(static Static) bool {
		return static.ID == id
	})
}

// NOTE: A host belongs to one site only: the web server picks the site by the host.
func (config *Config) checkStatics() error {
	if len(config.Statics) > maxStatics {
		return fmt.Errorf("too many sites (%v), expected up to %v", len(config.Statics),
			maxStatics)
	}
	hosts, files := map[string]string{}, 0
	for index := range config.Statics {
		static := &config.Statics[index]
		if static.normalize(); config.findStatic(static.ID) != index {
			return fmt.Errorf("duplicate site ID '%v'", static.ID)
		} else if config.findOutbound(static.ID) >= 0 || config.findFallback(static.ID) >= 0 {
			return fmt.Errorf("ID '%v' of site already exists", static.ID)
		} else if err := static.validate(); err != nil {
			return fmt.Errorf("failed to check site '%v': %w", static.ID, err)
		}
		for _, host := range static.Hosts {
			if first, found := hosts[host]; found {
				return fmt.Errorf("host '%v' of site '%v' is already in site '%v'", host,
					static.ID, first)
			}
			hosts[host] = static.ID
		}
		if files += len(static.Files); files > maxStaticFiles {
			return fmt.Errorf("too many files (%v), expected up to %v", files, maxStaticFiles)
		}
	}
	return nil
}

// NOTE: The route of a site exists while the site has a host other than "*": a route for every
// name would take all traffic. It is on while the site is on, unless switched off by hand, and
// keeps its place in the list.
func (config *Config) provideStatic(id string) error {
	static := config.Statics[config.findStatic(id)]
	params := static.routeHosts()
	index := slices.IndexFunc(config.Routes, func(route Route) bool {
		return route.Provided == id
	})
	if len(params) == 0 && index >= 0 {
		config.Routes = slices.Delete(config.Routes, index, index+1)
		return nil
	} else if len(params) == 0 {
		return nil
	} else if index >= 0 {
		route := &config.Routes[index]
		route.Directive, route.Target, route.Params = rules.DomainWildcard, id, params
		route.Enabled = static.Enabled && !route.Off
		return nil
	}
	key, err := makeKey()
	if err != nil {
		return err
	}
	route := Route{Key: key, ID: providedPrefix + id, Directive: rules.DomainWildcard,
		Target: id, Params: params, Provided: id, Enabled: static.Enabled}
	if config.findRouteID(route.ID) >= 0 {
		route.ID = config.NextRouteID()
	}
	config.Routes = slices.Insert(config.Routes, 0, route)
	return nil
}

// NOTE: Before version 12 static sites were an outbound type: every site of such an outbound
// becomes a site of its own, the first one under the ID of the outbound, so routes and the
// default target that pointed to the outbound point to that site. An outbound without sites
// becomes a site without hosts: its proxy still answers a route that points to it.
func (config *Config) adoptStatics() error {
	outbounds := []Outbound{}
	for _, outbound := range config.Outbounds {
		if outbound.Type != typeStatic {
			outbounds = append(outbounds, outbound)
		}
	}
	if len(outbounds) == len(config.Outbounds) {
		return nil
	}
	legacy := config.Outbounds
	config.Outbounds = outbounds
	for _, outbound := range legacy {
		if outbound.Type != typeStatic {
			continue
		}
		sites := []StaticSite{{}}
		if outbound.LegacyStatic != nil && len(outbound.LegacyStatic.Sites) != 0 {
			sites = outbound.LegacyStatic.Sites
		}
		for index, site := range sites {
			static := Static{ID: outbound.ID, Enabled: outbound.Enabled,
				Hosts: slices.Clone(site.Hosts), Files: slices.Clone(site.Files)}
			if index > 0 || config.TargetExists(static.ID) {
				static.ID = config.NextID(outbound.ID)
			}
			static.normalize()
			config.Statics = append(config.Statics, static)
			if err := config.provideStatic(static.ID); err != nil {
				return fmt.Errorf("failed to add route of site '%v': %w", static.ID, err)
			}
		}
		for index := range config.Fallbacks {
			fallback := &config.Fallbacks[index]
			fallback.Outbounds = slices.DeleteFunc(fallback.Outbounds, func(member string) bool {
				return member == outbound.ID
			})
		}
		config.renameExit(outbound.ID, "")
	}
	return nil
}

func (static *Static) normalize() {
	static.ID = strings.TrimSpace(static.ID)
	hosts := []string{}
	for _, host := range static.Hosts {
		if host = NormalizeStaticHost(host); host != "" && !slices.Contains(hosts, host) {
			hosts = append(hosts, host)
		}
	}
	static.Hosts = hosts
	if static.Files == nil {
		static.Files = []StaticFile{}
	}
	for index := range static.Files {
		file := &static.Files[index]
		file.Path, file.Type = NormalizeStaticPath(file.Path), strings.TrimSpace(file.Type)
		if file.Status == 0 {
			file.Status = http.StatusOK
		}
	}
}

func (static *Static) validate() error {
	if err := validateIdentifier(static.ID); err != nil {
		return err
	}
	for _, host := range static.Hosts {
		if host != StaticAnyHost && !staticHostPattern.MatchString(host) {
			return fmt.Errorf("invalid host '%v'", host)
		}
	}
	paths := map[string]bool{}
	for _, file := range static.Files {
		if file.Path != StaticAnyPath && !strings.HasPrefix(file.Path, "/") {
			return fmt.Errorf("invalid path '%v'", file.Path)
		} else if paths[file.Path] {
			return fmt.Errorf("duplicate path '%v'", file.Path)
		} else if err := validateRange("status of '"+file.Path+"'", file.Status, 100,
			599); err != nil {
			return err
		} else if !IsStaticHash(file.Hash) {
			return fmt.Errorf("invalid content hash of '%v'", file.Path)
		} else if file.Size < 0 {
			return fmt.Errorf("invalid size of '%v'", file.Path)
		} else if strings.ContainsAny(file.Type, "\r\n") {
			return fmt.Errorf("invalid content type of '%v'", file.Path)
		}
		paths[file.Path] = true
	}
	return nil
}

func (static *Static) routeHosts() []string {
	result := []string{}
	for _, host := range static.Hosts {
		if host != StaticAnyHost {
			result = append(result, host)
		}
	}
	return result
}

func (static Static) Clone() Static {
	static.Hosts, static.Files = slices.Clone(static.Hosts), slices.Clone(static.Files)
	return static
}
