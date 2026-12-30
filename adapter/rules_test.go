package adapter

import (
	"net/netip"
	"testing"

	"github.com/UnboundTechCo/dxtun/owner"
)

// packet is what the system looks for a way for.
type packet struct {
	marked   bool
	protocol int
	port     uint16
	to       string
	from     string // address and port, "" when it doesn't matter
}

// table is where the way of a packet was found.
type table string

// wayOf goes through the rules the way Linux does. neighbor says that the
// network's table has a way to the address besides the one to the internet,
// and open that the interface is there.
func wayOf(rules []rule, p packet, neighbor, open bool) table {
	address := netip.MustParseAddr(p.to)
	from, _ := netip.ParseAddrPort(p.from)
	skipping := false
	for _, r := range rules {
		fits := (!r.marked || p.marked) && (r.port == 0 || r.port == p.port && r.protocol == p.protocol) &&
			(!r.to.IsValid() || r.to.Contains(address)) && (!r.from.IsValid() || r.from == from)
		switch {
		case r.action == end:
			skipping = false
		case skipping || !fits:
		case r.action == skip:
			skipping = true
		case r.action == tunnel && open:
			return "tunnel"
		case r.action == network, r.action == neighbors && neighbor:
			return "network"
		}
	}
	return "network" // the rules of the system, which come after ours
}

// B6, C2, C4, C6, C8, F2, K4: what goes into the interface and what does not.
func TestRules(t *testing.T) {
	const tcp, udp = protocolTCP, protocolUDP
	keep := []owner.Connection{
		{Source: netip.MustParseAddrPort("192.168.1.5:40000"), Destination: netip.MustParseAddrPort("203.0.113.7:443")},
		{Source: netip.MustParseAddrPort("[2001:db8::5]:40000"), Destination: netip.MustParseAddrPort("[2001:db8::7]:443")},
	}
	for _, test := range []struct {
		what     string
		packet   packet
		neighbor bool
		want     table
	}{
		{"a site", packet{false, tcp, 443, "93.184.216.34", ""}, false, "tunnel"},
		{"a site that the network claims to have", packet{false, tcp, 443, "93.184.216.34", ""}, true, "tunnel"},
		{"a carrier's address", packet{false, tcp, 443, "100.64.0.1", ""}, true, "tunnel"},
		{"our own socket", packet{true, tcp, 443, "93.184.216.34", ""}, false, "network"},
		{"our own lookup", packet{true, udp, 53, "192.168.1.1", ""}, true, "network"},
		{"a connection of the core from before", packet{false, tcp, 443, "203.0.113.7", "192.168.1.5:40000"}, false, "network"},
		{"a new one to the same server", packet{false, tcp, 443, "203.0.113.7", "192.168.1.5:40001"}, false, "tunnel"},
		{"one from before over IPv6", packet{false, tcp, 443, "2001:db8::7", "[2001:db8::5]:40000"}, false, "network"},
		{"a lookup at the router", packet{false, udp, 53, "192.168.1.1", ""}, true, "tunnel"},
		{"the same over TCP", packet{false, tcp, 53, "192.168.1.1", ""}, true, "tunnel"},
		{"a lookup in the world", packet{false, udp, 53, "8.8.8.8", ""}, false, "tunnel"},
		{"the router", packet{false, tcp, 80, "192.168.1.1", ""}, true, "network"},
		{"private, but not here", packet{false, tcp, 80, "10.20.30.40", ""}, false, "tunnel"},
		{"the tunnel's own network", packet{false, tcp, 853, "172.18.0.2", ""}, true, "network"},
		{"a block page", packet{false, tcp, 80, "10.10.34.35", ""}, true, "tunnel"},
		{"its neighbor", packet{false, tcp, 80, "10.10.34.37", ""}, true, "network"},
		{"finding a TV", packet{false, udp, 1900, "239.255.255.250", ""}, false, "network"},
		{"broadcast", packet{false, udp, 67, "255.255.255.255", ""}, false, "network"},
		{"an IPv6 site", packet{false, tcp, 443, "2606:4700::1", ""}, true, "tunnel"},
		{"our own IPv6 socket", packet{true, tcp, 443, "2606:4700::1", ""}, true, "network"},
		{"a lookup over IPv6", packet{false, udp, 53, "fe80::1", ""}, true, "tunnel"},
		{"IPv6 at home", packet{false, tcp, 80, "fd00::1", ""}, true, "network"},
		{"link-local", packet{false, tcp, 80, "fe80::1", ""}, true, "network"},
	} {
		rules := rulesFor(netip.MustParseAddr(test.packet.to).Is6(), keep)
		if got := wayOf(rules, test.packet, test.neighbor, true); got != test.want {
			t.Errorf("%s: goes to the %s, want the %s", test.what, got, test.want)
		}
		if got := wayOf(rules, test.packet, test.neighbor, false); got != "network" {
			t.Errorf("%s: goes to the %s when the interface is gone", test.what, got)
		}
	}
}

func TestKnowsPorts(t *testing.T) {
	for release, want := range map[string]bool{
		"4.15.0-213-generic": false, "3.10.0-1160.el7.x86_64": false, "4.17.0": true,
		"4.18.0-553.el8_10.x86_64": true, "6.8.0-49-generic": true, "5.15.167.4-microsoft-standard-WSL2": true, "strange": true,
	} {
		if knowsPorts(release) != want {
			t.Errorf("%s: %v", release, !want)
		}
	}
}
