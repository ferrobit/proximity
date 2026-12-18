package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"proximity/internal/rules"
)

var sampleHash = strings.Repeat("a", 64)
var otherHash = strings.Repeat("b", 64)

func TestAddStatic_Defaults(t *testing.T) {
	config := Default()
	_, err := config.AddOutbound(Outbound{Type: TypeHost})
	require.NoError(t, err)
	added, err := config.AddStatic(Static{Enabled: true,
		Hosts: []string{" https://Example.TEST:8443/x", "example.test", "*.Example.test.", "*"},
		Files: []StaticFile{{Path: "index.html", Hash: sampleHash},
			{Path: "/a/../docs/", Type: " text/plain ", Status: 404, Hash: otherHash},
			{Path: "*", Hash: sampleHash}}})
	require.NoError(t, err)
	require.Equal(t, "Site 1", added.ID)
	require.Equal(t, []string{"example.test", "*.example.test", "*"}, added.Hosts)
	require.Equal(t, []StaticFile{{Path: "/index.html", Status: 200, Hash: sampleHash},
		{Path: "/docs/", Type: "text/plain", Status: 404, Hash: otherHash},
		{Path: "*", Status: 200, Hash: sampleHash}}, added.Files)
	require.Equal(t, []string{sampleHash, otherHash}, config.StaticHashes())
	require.True(t, config.TargetExists("Site 1"))
	require.Len(t, config.Routes, 1)
	route := config.Routes[0]
	require.Equal(t, Route{Key: route.Key, ID: "Routes of Site 1", Directive: rules.DomainWildcard,
		Target: "Site 1", Params: []string{"example.test", "*.example.test"}, Enabled: true,
		Provided: "Site 1"}, route)
	require.NoError(t, config.Validate())
	second, err := config.AddStatic(Static{})
	require.NoError(t, err)
	require.Equal(t, "Site 2", second.ID)
	require.Equal(t, []StaticFile{}, second.Files)
	require.Len(t, config.Routes, 1, "a site without names has no route")
	_, err = config.AddRoute(Route{ID: "Mine", Directive: rules.Domain, Target: "Site 2",
		Params: []string{"mine.test"}, Enabled: true})
	require.NoError(t, err)
	third, err := config.AddStatic(Static{ID: "Third", Hosts: []string{"c.test"}})
	require.NoError(t, err)
	require.Equal(t, "Routes of Third", config.Routes[0].ID, "a new route goes first")
	require.False(t, config.Routes[0].Enabled, "the route of a disabled site is off")
	require.Equal(t, "Third", third.ID)
	clone := config.Clone()
	clone.Statics[0].Hosts[0] = "changed.test"
	clone.Statics[0].Files[0].Path = "/changed"
	require.Equal(t, "example.test", config.Statics[0].Hosts[0])
	require.Equal(t, "/index.html", config.Statics[0].Files[0].Path)
	found, ok := config.FindStatic("Third")
	require.True(t, ok)
	require.Equal(t, []string{"c.test"}, found.Hosts)
	_, ok = config.FindStatic("None")
	require.False(t, ok)
	require.NoError(t, config.MoveStatic("Third", -5))
	require.Equal(t, "Third", config.Statics[0].ID)
	require.EqualError(t, config.MoveStatic("None", 1), "item does not exist")
}

func TestAddStatic_Invalid(t *testing.T) {
	for _, item := range []struct {
		static  Static
		message string
	}{
		{Static{ID: "HOST 1"}, "ID 'HOST 1' already exists"},
		{Static{ID: "DIRECT"}, "ID 'DIRECT' already exists"},
		{Static{ID: "bad/id"}, "failed to check site 'bad/id': invalid ID 'bad/id'"},
		{Static{Hosts: []string{"bad host"}}, "failed to check site 'Site 1': invalid host 'bad host'"},
		{Static{Hosts: []string{"a.test"}, Files: []StaticFile{{Path: "/", Hash: "x"}}},
			"failed to check site 'Site 1': invalid content hash of '/'"},
		{Static{Files: []StaticFile{{Path: "/", Hash: sampleHash}, {Path: "/", Hash: sampleHash}}},
			"failed to check site 'Site 1': duplicate path '/'"},
		{Static{Files: []StaticFile{{Path: "", Hash: sampleHash}}},
			"failed to check site 'Site 1': invalid path ''"},
		{Static{Files: []StaticFile{{Path: "/", Status: 99, Hash: sampleHash}}},
			"failed to check site 'Site 1': invalid status of '/' (99), expected 100..599"},
		{Static{Files: []StaticFile{{Path: "/", Hash: sampleHash, Size: -1}}},
			"failed to check site 'Site 1': invalid size of '/'"},
		{Static{Files: []StaticFile{{Path: "/", Hash: sampleHash, Type: "a\nb"}}},
			"failed to check site 'Site 1': invalid content type of '/'"},
		{Static{Hosts: []string{"taken.test"}},
			"host 'taken.test' of site 'Site 1' is already in site 'Taken'"},
		{Static{Files: make([]StaticFile, maxStaticFiles+1)},
			"failed to check site 'Site 1': invalid path ''"},
	} {
		config := Default()
		_, err := config.AddOutbound(Outbound{Type: TypeHost})
		require.NoError(t, err)
		_, err = config.AddStatic(Static{ID: "Taken", Hosts: []string{"taken.test"}})
		require.NoError(t, err)
		_, err = config.AddStatic(item.static)
		require.EqualError(t, err, item.message)
		require.Len(t, config.Statics, 1, item.message)
	}
	files := []StaticFile{}
	for index := range maxStaticFiles / 2 {
		files = append(files, StaticFile{Path: "/" + strings.Repeat("x", index%50) +
			string(rune('a'+index/50%26)) + string(rune('a'+index/1300)), Hash: sampleHash})
	}
	config := Default()
	for _, static := range []Static{{Files: files}, {Files: files}} {
		_, err := config.AddStatic(static)
		require.NoError(t, err)
	}
	_, err := config.AddStatic(Static{Files: files[:1]})
	require.EqualError(t, err, "too many files (10001), expected up to 10000")
	config = Default()
	for range maxStatics {
		_, err := config.AddStatic(Static{})
		require.NoError(t, err)
	}
	_, err = config.AddStatic(Static{})
	require.EqualError(t, err, "too many sites, expected up to 100")
	config.Statics = append(config.Statics, Static{ID: "Extra"})
	require.EqualError(t, config.Validate(), "too many sites (101), expected up to 100")
	config.Statics = []Static{{ID: "Same"}, {ID: "Same"}}
	require.EqualError(t, config.Validate(), "duplicate site ID 'Same'")
	config.Statics = []Static{{ID: "Same"}}
	config.Fallbacks = []Fallback{{ID: "Same", URL: defaultHealthURL, Interval: 60}}
	require.EqualError(t, config.Validate(), "ID 'Same' of site already exists")
}

func TestUpdateStatic_Route(t *testing.T) {
	config := Default()
	_, err := config.AddStatic(Static{ID: "A", Enabled: true, Hosts: []string{"a.test"}})
	require.NoError(t, err)
	_, err = config.AddStatic(Static{ID: "B", Enabled: true, Hosts: []string{"b.test"}})
	require.NoError(t, err)
	key := config.Routes[1].Key
	require.NoError(t, config.MoveRoute(key, 1))
	config.Settings.DefaultTarget = "A"
	require.NoError(t, config.UpdateStatic("A", Static{ID: "Renamed", Enabled: true,
		HTTPS: true, Hosts: []string{"a.test", "*.a.test"}}))
	route := config.Routes[1]
	require.Equal(t, key, route.Key, "the route keeps its place")
	require.Equal(t, "Routes of Renamed", route.ID)
	require.Equal(t, "Renamed", route.Target)
	require.Equal(t, []string{"a.test", "*.a.test"}, route.Params)
	require.Equal(t, "Renamed", config.Settings.DefaultTarget)
	require.True(t, config.Statics[0].HTTPS)
	require.NoError(t, config.UpdateRoute(key, Route{Enabled: false}))
	require.False(t, config.Routes[1].Enabled)
	require.True(t, config.Routes[1].Off)
	require.NoError(t, config.UpdateStatic("Renamed", Static{Enabled: true,
		Hosts: []string{"a.test"}}))
	require.False(t, config.Routes[1].Enabled, "switched off by hand stays off")
	require.Equal(t, "Renamed", config.Statics[0].ID, "an empty ID keeps the old one")
	require.NoError(t, config.UpdateRoute(key, Route{Enabled: true}))
	require.True(t, config.Routes[1].Enabled)
	require.False(t, config.Routes[1].Off)
	require.NoError(t, config.UpdateStatic("Renamed", Static{Hosts: []string{"a.test"}}))
	require.False(t, config.Routes[1].Enabled, "a disabled site has its route off")
	require.NoError(t, config.UpdateRoute(key, Route{Enabled: true}))
	require.False(t, config.Routes[1].Enabled)
	require.EqualError(t, config.RemoveRoute(key), "provided route is read-only")
	err = config.UpdateStatic("Renamed", Static{ID: "Other", Hosts: []string{"b.test"}})
	require.EqualError(t, err, "host 'b.test' of site 'B' is already in site 'Other'")
	require.Equal(t, "Renamed", config.Statics[0].ID, "a failed change keeps the site")
	require.Equal(t, "Routes of Renamed", config.Routes[1].ID)
	require.Equal(t, "Renamed", config.Settings.DefaultTarget)
	require.EqualError(t, config.UpdateStatic("Renamed", Static{ID: "B"}),
		"ID 'B' already exists")
	require.EqualError(t, config.UpdateStatic("None", Static{}), "site 'None' does not exist")
	require.NoError(t, config.UpdateStatic("Renamed", Static{Hosts: []string{"*"}}))
	require.Len(t, config.Routes, 1, "the route is gone with the last host")
	require.NoError(t, config.RemoveStatic("B"))
	require.Empty(t, config.Routes)
	require.NoError(t, config.RemoveStatic("Renamed"))
	require.Equal(t, TargetDirect, config.Settings.DefaultTarget)
	require.EqualError(t, config.RemoveStatic("Renamed"), "site 'Renamed' does not exist")
	require.Equal(t, []Static{}, config.Statics)
}

func TestOpen_StaticOutbounds(t *testing.T) {
	directory := t.TempDir()
	legacy := map[string]any{"version": 11, "secret": "c2VjcmV0",
		"settings": map[string]any{"default_target": "Static 1", "mixed_port": 7899,
			"bind_address": "*", "log_level": "warning", "probe_target": "1.1.1.1:443",
			"check_interval": 30},
		"outbounds": []map[string]any{
			{"id": "Host 1", "type": "host", "enabled": true, "slot": 1},
			{"id": "Static 1", "type": "static", "enabled": true, "slot": 2,
				"static": map[string]any{"sites": []map[string]any{
					{"hosts": []string{"a.test", "*"}, "files": []map[string]any{
						{"path": "/", "status": 200, "hash": sampleHash, "size": 1}}},
					{"hosts": []string{"b.test"}, "files": []map[string]any{}}}}},
			{"id": "Static 2", "type": "static", "slot": 3},
			{"id": "Socks", "type": "socks5", "enabled": true, "slot": 4,
				"socks5": map[string]any{"server": "proxy.test", "port": 1080},
				"dns":    map[string]any{"exit": "Static 1"}}},
		"fallbacks": []map[string]any{{"id": "Pair", "enabled": true,
			"outbounds": []string{"Static 1", "Host 1"}}},
		"routes": []map[string]any{{"key": "k1", "id": "Mine", "directive": "DOMAIN",
			"target": "Static 2", "params": []string{"mine.test"}, "enabled": true}}}
	data, err := json.Marshal(legacy)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(directory, fileName), data, 0o600))
	store, err := Open(directory)
	require.NoError(t, err)
	require.Empty(t, store.Problems().Items)
	snapshot := store.Snapshot()
	require.Equal(t, currentVersion, snapshot.Version)
	require.Len(t, snapshot.Outbounds, 2)
	require.Equal(t, []Static{
		{ID: "Static 1", Enabled: true, Hosts: []string{"a.test", "*"},
			Files: []StaticFile{{Path: "/", Status: 200, Hash: sampleHash, Size: 1}}},
		{ID: "Static 1 1", Enabled: true, Hosts: []string{"b.test"}, Files: []StaticFile{}},
		{ID: "Static 2", Hosts: []string{}, Files: []StaticFile{}}}, snapshot.Statics)
	require.Equal(t, []string{"Routes of Static 1 1", "Routes of Static 1", "Mine"},
		[]string{snapshot.Routes[0].ID, snapshot.Routes[1].ID, snapshot.Routes[2].ID})
	require.Equal(t, []string{"a.test"}, snapshot.Routes[1].Params)
	require.Equal(t, "Static 2", snapshot.Routes[2].Target)
	require.Equal(t, "Static 1", snapshot.Settings.DefaultTarget)
	require.Equal(t, []string{"Host 1"}, snapshot.Fallbacks[0].Outbounds)
	require.Equal(t, "", snapshot.Outbounds[1].DNS.Exit)
	require.Nil(t, snapshot.Outbounds[1].LegacyStatic)
	_, err = snapshot.AddOutbound(Outbound{Type: typeStatic})
	require.EqualError(t, err, "unexpected outbound type 'static'")
	backup := snapshot.Export(time.Unix(1700000000, 0))
	require.Len(t, backup.Statics, 3)
	restored := Default()
	require.NoError(t, restored.Import(backup, true))
	require.Equal(t, snapshot.Statics, restored.Statics)
}

func TestNormalizeStatic_Names(t *testing.T) {
	for source, expected := range map[string]string{"Example.test": "example.test",
		"http://a.test/path": "a.test", "a.test:80": "a.test", "[::1]:443": "::1",
		"*.A.test.": "*.a.test", " * ": "*"} {
		require.Equal(t, expected, NormalizeStaticHost(source), source)
	}
	for source, expected := range map[string]string{"a/b": "/a/b", "/a//b/": "/a/b/",
		"/": "/", "*": "*", "/../x": "/x", "": ""} {
		require.Equal(t, expected, NormalizeStaticPath(source), source)
	}
}
