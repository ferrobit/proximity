package config

import (
	"fmt"
	"net"
	"net/http"
	"path"
	"regexp"
	"slices"
	"strings"
)

type StaticOptions struct {
	Sites []StaticSite `json:"sites"`
}

type StaticSite struct {
	Hosts []string     `json:"hosts"`
	Files []StaticFile `json:"files"`
}

// NOTE: A file body lives outside proximity.json, in the content store of the configuration
// folder, named by the SHA-256 of the body: the list of outbounds that the UI reads every few
// seconds stays small. Path "*" answers every path that no other file of the site has.
type StaticFile struct {
	Path   string `json:"path"`
	Type   string `json:"type"`
	Status int    `json:"status"`
	Hash   string `json:"hash"`
	Size   int64  `json:"size"`
}

const StaticAnyHost = "*"
const StaticAnyPath = "*"
const maxStaticSites = 100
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

func (options *StaticOptions) normalize() {
	if options.Sites == nil {
		options.Sites = []StaticSite{}
	}
	for index := range options.Sites {
		site := &options.Sites[index]
		hosts := []string{}
		for _, host := range site.Hosts {
			if host = NormalizeStaticHost(host); host != "" && !slices.Contains(hosts, host) {
				hosts = append(hosts, host)
			}
		}
		site.Hosts = hosts
		if site.Files == nil {
			site.Files = []StaticFile{}
		}
		for number := range site.Files {
			file := &site.Files[number]
			file.Path, file.Type = NormalizeStaticPath(file.Path), strings.TrimSpace(file.Type)
			if file.Status == 0 {
				file.Status = http.StatusOK
			}
		}
	}
}

func (options *StaticOptions) validate() error {
	if len(options.Sites) > maxStaticSites {
		return fmt.Errorf("too many sites (%v), expected up to %v", len(options.Sites),
			maxStaticSites)
	}
	hosts, files := map[string]int{}, 0
	for index, site := range options.Sites {
		label := fmt.Sprintf("site #%v", index+1)
		if len(site.Hosts) == 0 {
			return fmt.Errorf("%v has no hosts", label)
		}
		for _, host := range site.Hosts {
			if host != StaticAnyHost && !staticHostPattern.MatchString(host) {
				return fmt.Errorf("invalid host '%v' of %v", host, label)
			} else if first, found := hosts[host]; found {
				return fmt.Errorf("host '%v' of %v is already in site #%v", host, label, first+1)
			}
			hosts[host] = index
		}
		paths := map[string]bool{}
		for _, file := range site.Files {
			if file.Path != StaticAnyPath && !strings.HasPrefix(file.Path, "/") {
				return fmt.Errorf("invalid path '%v' of %v", file.Path, label)
			} else if paths[file.Path] {
				return fmt.Errorf("duplicate path '%v' of %v", file.Path, label)
			} else if err := validateRange("status of '"+file.Path+"'", file.Status, 100,
				599); err != nil {
				return err
			} else if !IsStaticHash(file.Hash) {
				return fmt.Errorf("invalid content hash of '%v' of %v", file.Path, label)
			} else if file.Size < 0 {
				return fmt.Errorf("invalid size of '%v' of %v", file.Path, label)
			} else if strings.ContainsAny(file.Type, "\r\n") {
				return fmt.Errorf("invalid content type of '%v' of %v", file.Path, label)
			}
			paths[file.Path] = true
		}
		if files += len(site.Files); files > maxStaticFiles {
			return fmt.Errorf("too many files (%v), expected up to %v", files, maxStaticFiles)
		}
	}
	return nil
}

func (options StaticOptions) clone() StaticOptions {
	options.Sites = slices.Clone(options.Sites)
	for index := range options.Sites {
		options.Sites[index].Hosts = slices.Clone(options.Sites[index].Hosts)
		options.Sites[index].Files = slices.Clone(options.Sites[index].Files)
	}
	return options
}

// NOTE: Hashes of every file body the configuration refers to, for the clean-up of the
// content store and for the backup.
func (config *Config) StaticHashes() []string {
	result := []string{}
	for _, outbound := range config.Outbounds {
		if outbound.Static == nil {
			continue
		}
		for _, site := range outbound.Static.Sites {
			for _, file := range site.Files {
				if !slices.Contains(result, file.Hash) {
					result = append(result, file.Hash)
				}
			}
		}
	}
	return result
}
