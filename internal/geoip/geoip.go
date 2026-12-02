package geoip

import (
	"fmt"
	"net/netip"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/oschwald/maxminddb-golang"
)

type Database struct {
	path     string
	mutex    sync.Mutex
	modified time.Time
	size     int64
	networks map[string][]netip.Prefix
}

const LocalCode = "lan"

// NOTE: mihomo matches GEOIP,LAN without the database: private, unspecified, loopback,
// multicast and link-local addresses.
var localNetworks = []netip.Prefix{netip.MustParsePrefix("0.0.0.0/32"),
	netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("127.0.0.0/8"),
	netip.MustParsePrefix("169.254.0.0/16"), netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.168.0.0/16"), netip.MustParsePrefix("224.0.0.0/4"),
	netip.MustParsePrefix("::/128"), netip.MustParsePrefix("::1/128"),
	netip.MustParsePrefix("fc00::/7"), netip.MustParsePrefix("fe80::/10"),
	netip.MustParsePrefix("ff00::/8")}

func NewDatabase(path string) *Database {
	return &Database{path: path, networks: map[string][]netip.Prefix{}}
}

func (database *Database) Networks(code string) ([]netip.Prefix, error) {
	if code = strings.ToLower(code); code == LocalCode {
		return slices.Clone(localNetworks), nil
	}
	database.mutex.Lock()
	defer database.mutex.Unlock()
	info, err := os.Stat(database.path)
	if err != nil {
		return nil, fmt.Errorf("failed to read GeoIP database '%v': %w", database.path, err)
	} else if !info.ModTime().Equal(database.modified) || info.Size() != database.size {
		database.modified, database.size = info.ModTime(), info.Size()
		database.networks = map[string][]netip.Prefix{}
	}
	if result, found := database.networks[code]; found {
		return result, nil
	} else if result, err = database.collect(code); err != nil {
		return nil, fmt.Errorf("failed to read GeoIP database '%v': %w", database.path, err)
	} else {
		database.networks[code] = result
		return result, nil
	}
}

func (database *Database) collect(code string) ([]netip.Prefix, error) {
	reader, err := maxminddb.Open(database.path)
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	result := []netip.Prefix{}
	networks := reader.Networks(maxminddb.SkipAliasedNetworks)
	for networks.Next() {
		var record any
		network, err := networks.Network(&record)
		if err != nil {
			return nil, err
		} else if !recordHas(record, code) {
			continue
		}
		bits, size := network.Mask.Size()
		if address, ok := netip.AddrFromSlice(network.IP); !ok {
			continue
		} else if address.Is4In6() && size == 128 {
			result = append(result, netip.PrefixFrom(address.Unmap(), bits-96))
		} else {
			result = append(result, netip.PrefixFrom(address.Unmap(), bits))
		}
	}
	if err = networks.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func recordHas(record any, code string) bool {
	switch value := record.(type) {
	case string:
		return strings.EqualFold(value, code)
	case []any:
		return slices.ContainsFunc(value, func(item any) bool {
			text, ok := item.(string)
			return ok && strings.EqualFold(text, code)
		})
	case map[string]any:
		if country, ok := value["country"].(map[string]any); ok {
			text, ok := country["iso_code"].(string)
			return ok && strings.EqualFold(text, code)
		}
	}
	return false
}
