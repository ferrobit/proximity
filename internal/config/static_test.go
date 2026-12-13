package config

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

var sampleHash = strings.Repeat("a", 64)
var otherHash = strings.Repeat("b", 64)

func TestAddOutbound_Static(t *testing.T) {
	config := Default()
	_, err := config.AddOutbound(Outbound{Type: TypeHost})
	require.NoError(t, err)
	added, err := config.AddOutbound(Outbound{Type: TypeStatic, Enabled: true,
		Static: &StaticOptions{Sites: []StaticSite{{
			Hosts: []string{" https://Example.TEST:8443/x", "example.test", "*.Example.test."},
			Files: []StaticFile{{Path: "index.html", Hash: sampleHash},
				{Path: "/a/../docs/", Type: " text/plain ", Status: 404, Hash: otherHash},
				{Path: "*", Hash: sampleHash}}}}}})
	require.NoError(t, err)
	require.Equal(t, "Static 1", added.ID)
	require.Equal(t, "Static", TypeLabel(TypeStatic))
	require.Equal(t, CarrierTCP, added.Carrier())
	require.Empty(t, added.Hosts())
	site := added.Static.Sites[0]
	require.Equal(t, []string{"example.test", "*.example.test"}, site.Hosts)
	require.Equal(t, []StaticFile{{Path: "/index.html", Status: 200, Hash: sampleHash},
		{Path: "/docs/", Type: "text/plain", Status: 404, Hash: otherHash},
		{Path: "*", Status: 200, Hash: sampleHash}}, site.Files)
	require.Equal(t, []string{sampleHash, otherHash}, config.StaticHashes())
	clone := config.Clone()
	clone.Outbounds[1].Static.Sites[0].Hosts[0] = "changed.test"
	clone.Outbounds[1].Static.Sites[0].Files[0].Path = "/changed"
	require.Equal(t, "example.test", config.Outbounds[1].Static.Sites[0].Hosts[0])
	require.Equal(t, "/index.html", config.Outbounds[1].Static.Sites[0].Files[0].Path)
	empty, err := config.AddOutbound(Outbound{Type: TypeStatic})
	require.NoError(t, err)
	require.Equal(t, []StaticSite{}, empty.Static.Sites)
	other, err := config.AddOutbound(Outbound{Type: TypeHost, Static: &StaticOptions{}})
	require.NoError(t, err)
	require.Nil(t, other.Static)
}

func TestAddOutbound_StaticInvalid(t *testing.T) {
	site := func(hosts []string, files ...StaticFile) Outbound {
		return Outbound{Type: TypeStatic, Static: &StaticOptions{Sites: []StaticSite{{
			Hosts: hosts, Files: files}}}}
	}
	for _, item := range []struct {
		outbound Outbound
		message  string
	}{
		{site(nil), "site #1 has no hosts"},
		{site([]string{"bad host"}), "invalid host 'bad host' of site #1"},
		{site([]string{"a.test"}, StaticFile{Path: "/", Hash: "x"}),
			"invalid content hash of '/' of site #1"},
		{site([]string{"a.test"}, StaticFile{Path: "/", Hash: sampleHash},
			StaticFile{Path: "/", Hash: sampleHash}), "duplicate path '/' of site #1"},
		{site([]string{"a.test"}, StaticFile{Path: "", Hash: sampleHash}),
			"invalid path '' of site #1"},
		{site([]string{"a.test"}, StaticFile{Path: "/", Status: 99, Hash: sampleHash}),
			"invalid status of '/' (99), expected 100..599"},
		{site([]string{"a.test"}, StaticFile{Path: "/", Hash: sampleHash, Size: -1}),
			"invalid size of '/' of site #1"},
		{site([]string{"a.test"}, StaticFile{Path: "/", Hash: sampleHash, Type: "a\nb"}),
			"invalid content type of '/' of site #1"},
		{Outbound{Type: TypeStatic, Static: &StaticOptions{Sites: []StaticSite{
			{Hosts: []string{"*"}}, {Hosts: []string{"*"}}}}},
			"host '*' of site #2 is already in site #1"},
		{Outbound{Type: TypeStatic, Static: &StaticOptions{
			Sites: make([]StaticSite, maxStaticSites+1)}}, "too many sites (101), expected up to 100"},
		{site([]string{"a.test"}, make([]StaticFile, maxStaticFiles+1)...),
			"invalid path '' of site #1"},
	} {
		config := Default()
		_, err := config.AddOutbound(item.outbound)
		require.EqualError(t, err, item.message)
	}
	files := []StaticFile{}
	for index := range maxStaticFiles / 2 {
		files = append(files, StaticFile{Path: "/" + strings.Repeat("x", index%50) +
			string(rune('a'+index/50%26)) + string(rune('a'+index/1300)), Hash: sampleHash})
	}
	config := Default()
	_, err := config.AddOutbound(Outbound{Type: TypeStatic, Static: &StaticOptions{Sites: []StaticSite{
		{Hosts: []string{"a.test"}, Files: files}, {Hosts: []string{"b.test"}, Files: files},
		{Hosts: []string{"c.test"}, Files: files[:1]}}}})
	require.EqualError(t, err, "too many files (10001), expected up to 10000")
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
