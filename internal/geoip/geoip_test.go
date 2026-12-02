package geoip

import (
	"bytes"
	"encoding/binary"
	"net/netip"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type sampleNetwork struct {
	prefix string
	value  any
}

func TestDatabase_Networks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "geoip.metadb")
	require.NoError(t, os.WriteFile(path, makeDatabase([]sampleNetwork{
		{"192.0.2.0/24", "ru"}, {"198.51.100.0/24", []any{"cn", "ru"}},
		{"203.0.113.0/24", map[string]any{"country": map[string]any{"iso_code": "DE"}}},
		{"2001:db8::/32", "ru"}}), 0o600))
	database := NewDatabase(path)
	{
		networks, err := database.Networks("RU")
		require.NoError(t, err)
		require.Equal(t, []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24"),
			netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("2001:db8::/32")},
			networks)
		networks, err = database.Networks("cn")
		require.NoError(t, err)
		require.Equal(t, []netip.Prefix{netip.MustParsePrefix("198.51.100.0/24")}, networks)
		networks, err = database.Networks("de")
		require.NoError(t, err)
		require.Equal(t, []netip.Prefix{netip.MustParsePrefix("203.0.113.0/24")}, networks)
		networks, err = database.Networks("zz")
		require.NoError(t, err)
		require.Empty(t, networks)
	}
	{
		networks, err := database.Networks("LAN")
		require.NoError(t, err)
		require.Len(t, networks, 12)
		require.Contains(t, networks, netip.MustParsePrefix("10.0.0.0/8"))
		require.Contains(t, networks, netip.MustParsePrefix("fe80::/10"))
	}
	{
		require.NoError(t, os.WriteFile(path, makeDatabase([]sampleNetwork{
			{"2001:db8::/32", "ru"}}), 0o600))
		later := time.Now().Add(time.Hour)
		require.NoError(t, os.Chtimes(path, later, later))
		networks, err := database.Networks("ru")
		require.NoError(t, err)
		require.Equal(t, []netip.Prefix{netip.MustParsePrefix("2001:db8::/32")}, networks)
	}
	{
		require.NoError(t, os.WriteFile(path, []byte("broken"), 0o600))
		_, err := database.Networks("ru")
		require.ErrorContains(t, err, "failed to read GeoIP database '"+path+"'")
		_, err = NewDatabase(filepath.Join(t.TempDir(), "missing")).Networks("ru")
		require.ErrorContains(t, err, "failed to read GeoIP database")
	}
}

func TestRecordHas_Values(t *testing.T) {
	require.True(t, recordHas("RU", "ru"))
	require.False(t, recordHas([]any{1, "cn"}, "ru"))
	require.False(t, recordHas(map[string]any{"country": "ru"}, "ru"))
	require.False(t, recordHas(map[string]any{"country": map[string]any{"iso_code": 1}}, "ru"))
	require.False(t, recordHas(7, "ru"))
}

func makeDatabase(networks []sampleNetwork) []byte {
	nodes, data, offsets := [][2]int{{-1, -1}}, []byte{}, []int{}
	for index, network := range networks {
		prefix := netip.MustParsePrefix(network.prefix)
		address, bits := prefix.Addr().As16(), prefix.Bits()
		if prefix.Addr().Is4() {
			bits += 96
		}
		offsets = append(offsets, len(data))
		data = append(data, encodeValue(network.value)...)
		node := 0
		for depth := range bits {
			bit := int(address[depth/8]>>(7-depth%8)) & 1
			if depth == bits-1 {
				nodes[node][bit] = -2 - index
			} else if nodes[node][bit] < 0 {
				nodes = append(nodes, [2]int{-1, -1})
				nodes[node][bit] = len(nodes) - 1
			}
			node = nodes[node][bit]
		}
	}
	result, count := []byte{}, len(nodes)
	for _, node := range nodes {
		for _, record := range node {
			value := record
			if record == -1 {
				value = count
			} else if record <= -2 {
				value = count + 16 + offsets[-2-record]
			}
			result = append(result, byte(value>>16), byte(value>>8), byte(value))
		}
	}
	result = append(append(result, make([]byte, 16)...), data...)
	result = append(result, []byte("\xab\xcd\xefMaxMind.com")...)
	return append(result, encodeValue(map[string]any{"node_count": uint32(count),
		"record_size": uint16(24), "ip_version": uint16(6), "database_type": "Meta-geoip0",
		"languages": []any{}, "binary_format_major_version": uint16(2),
		"binary_format_minor_version": uint16(0), "build_epoch": uint64(1),
		"description": map[string]any{}})...)
}

func encodeValue(value any) []byte {
	buffer := bytes.Buffer{}
	switch value := value.(type) {
	case string:
		buffer.WriteByte(0x40 | byte(len(value)))
		buffer.WriteString(value)
	case uint16:
		buffer.WriteByte(0xa0 | 2)
		buffer.Write(binary.BigEndian.AppendUint16(nil, value))
	case uint32:
		buffer.WriteByte(0xc0 | 4)
		buffer.Write(binary.BigEndian.AppendUint32(nil, value))
	case uint64:
		buffer.Write([]byte{8, 9 - 7})
		buffer.Write(binary.BigEndian.AppendUint64(nil, value))
	case []any:
		buffer.Write([]byte{byte(len(value)), 11 - 7})
		for _, item := range value {
			buffer.Write(encodeValue(item))
		}
	case map[string]any:
		buffer.WriteByte(0xe0 | byte(len(value)))
		names := []string{}
		for name := range value {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			buffer.Write(encodeValue(name))
			buffer.Write(encodeValue(value[name]))
		}
	}
	return buffer.Bytes()
}
