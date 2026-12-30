package adapter

import (
	"net/netip"
	"strings"
)

// serversIn reads the DNS servers out of the text of a resolv.conf(5).
func serversIn(text string) []netip.Addr {
	var servers []netip.Addr
	for line := range strings.Lines(text) {
		words := strings.Fields(line)
		if len(words) < 2 || words[0] != "nameserver" {
			continue
		}
		if server, err := netip.ParseAddr(words[1]); err == nil {
			servers = append(servers, server.Unmap())
		}
	}
	return servers
}

// resolvedCommands have systemd-resolved ask servers, over the interface name,
// for every name (resolvectl(1)). It asks the servers of each interface over
// that interface, whatever the routes say, so without them lookups would
// leave beside the tunnel (K4). The rest may fail: an older one doesn't know
// all of them.
func resolvedCommands(name string, servers []netip.Addr) (needed, rest [][]string) {
	ask := []string{"dns", name}
	for _, server := range servers {
		ask = append(ask, server.String())
	}
	return [][]string{ask, {"domain", name, "~."}}, [][]string{
		{"default-route", name, "yes"},
		// The tunnel answers some questions itself, which no signature covers,
		// and speaks plain DNS only.
		{"dnssec", name, "no"},
		{"dnsovertls", name, "no"},
		// Nobody is behind the interface who would answer these.
		{"llmnr", name, "no"},
		{"mdns", name, "no"},
	}
}
