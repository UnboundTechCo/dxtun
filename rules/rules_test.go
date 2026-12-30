package rules

import (
	"net/netip"
	"testing"

	"github.com/UnboundTechCo/dxtun/split"
)

// C1 to C9, line by line, and what comes before what.
func TestDecide(t *testing.T) {
	none := func(string) bool { return false }
	everything := split.Addresses(split.NewRanges([]netip.Prefix{netip.MustParsePrefix("0.0.0.0/0")}))
	names := []split.Names{split.NewDomainSet(split.Domains{Under: []string{"listed.example"}})}
	dns := []netip.Addr{netip.MustParseAddr("172.18.0.2"), netip.MustParseAddr("fdfe:dcba:9876::2")}
	plain := Rules{DNS: dns}
	desktop := Rules{DNS: dns, Own: split.NewApps([]string{"core"}, false, none)}
	allDirect := Rules{DNS: dns, Split: split.Split{Mode: split.Exclude, Addresses: []split.Addresses{everything}}}
	byName := Rules{DNS: dns, Split: split.Split{Mode: split.Exclude, Names: names}}
	onlyNames := Rules{DNS: dns, Split: split.Split{Mode: split.Only, Names: names}}

	for _, test := range []struct {
		what        string
		rules       Rules
		destination string
		flow        Flow
		want        Way
	}{
		{"1: the core itself", desktop, "93.184.216.34:443", Flow{App: "/usr/bin/core"}, Direct},
		{"1: the core itself, IPv6", desktop, "[2606:4700::1]:443", Flow{App: "/usr/bin/core"}, Direct},
		{"1: not on phones", plain, "93.184.216.34:443", Flow{App: "/usr/bin/core"}, Proxy},
		{"3: the tunnel's DNS address", plain, "172.18.0.2:853", Flow{}, Refuse},
		{"3: the same over IPv6", plain, "[fdfe:dcba:9876::2]:853", Flow{}, Refuse},
		{"3: before the split", allDirect, "172.18.0.2:853", Flow{}, Refuse},
		{"4: IPv6 at home", plain, "[fd00::1]:80", Flow{}, Direct},
		{"4: link-local IPv6", plain, "[fe80::1]:80", Flow{}, Direct},
		{"5: all other IPv6", plain, "[2606:4700::1]:443", Flow{}, Refuse},
		{"5: before the split", allDirect, "[2606:4700::1]:443", Flow{}, Refuse},
		{"6: a block page", plain, "10.10.34.35:80", Flow{}, Proxy},
		{"6: before the split", allDirect, "10.10.34.35:80", Flow{}, Proxy},
		{"6: its neighbor is private", plain, "10.10.34.37:80", Flow{}, Direct},
		{"7: excluded", allDirect, "93.184.216.34:443", Flow{}, Direct},
		{"7: the name decides", byName, "93.184.216.34:443", Flow{}, AskName},
		{"7: excluded by name", byName, "93.184.216.34:443", Flow{Names: []string{"listed.example"}}, Direct},
		{"7: no name to be had", byName, "93.184.216.34:443", Flow{Last: true}, Proxy},
		{"7: not listed", onlyNames, "93.184.216.34:443", Flow{Last: true}, Direct},
		{"7: listed, but private", onlyNames, "192.168.1.1:443", Flow{Names: []string{"listed.example"}}, Direct},
		{"8: private", plain, "192.168.1.1:80", Flow{}, Direct},
		{"8: finding a TV", plain, "239.255.255.250:1900", Flow{}, Direct},
		{"8: broadcast", plain, "255.255.255.255:67", Flow{}, Direct},
		{"9: carrier addresses are not private", plain, "100.64.0.1:80", Flow{}, Proxy},
		{"9: everything else", plain, "93.184.216.34:443", Flow{}, Proxy},
	} {
		test.flow.Destination = netip.MustParseAddrPort(test.destination)
		if got := test.rules.Decide(test.flow); got != test.want {
			t.Errorf("%s: got %d, want %d", test.what, got, test.want)
		}
	}
	if plain.NeedsApp() || !desktop.NeedsApp() {
		t.Error("NeedsApp")
	}
}
