package adapter

import (
	"fmt"
	"net/netip"

	"github.com/UnboundTechCo/dxtun/owner"
	"github.com/UnboundTechCo/dxtun/rules"
)

// On Linux, rules say in which table of routes the system looks for the way of
// a packet (ip-rule(8)). They are tried in order: the first that fits counts,
// unless its table has no way for the packet. These lead everything into the
// tunnel but what the engine would only send out again.

// rule is one of them. What is not set in it fits everything.
type rule struct {
	action action
	// marked fits the packets of sockets that Prepare took out of the tunnel.
	marked bool
	// protocol and port fit what goes there, to what goes to these addresses.
	protocol int
	port     uint16
	to       netip.Prefix
	// from fits what comes from this address and port.
	from netip.AddrPort
}

type action int

const (
	// tunnel looks in the tunnel's table, where every way leads into it.
	tunnel action = iota
	// network looks in the table of the network.
	network
	// neighbors does too, but leaves its way out to the internet aside.
	neighbors
	// skip goes on behind end, as if the other rules were not there.
	skip
	end
)

const (
	protocolTCP = 6
	protocolUDP = 17
	dnsPort     = 53

	// mostKept is how many connections get a rule of their own.
	mostKept = 100
)

// knowsPorts tells whether a kernel of this release has rules by port, and
// remembers of a rule whose it is. Both came with 4.17.
func knowsPorts(release string) bool {
	var major, minor int
	if _, err := fmt.Sscanf(release, "%d.%d", &major, &minor); err != nil {
		return true // nobody knows
	}
	return major > 4 || major == 4 && minor >= 17
}

// rulesFor are the rules for IPv4 or for IPv6.
//
// They stay when the process is killed, and must do no harm then. The tunnel's
// table is empty as soon as the interface is gone, so nothing fits in it and
// the system goes on as without them.
func rulesFor(overIPv6 bool, keep []owner.Connection) []rule {
	all := []rule{{action: skip, marked: true}} // F2
	for _, connection := range keep {
		if connection.Source.Addr().Is6() == overIPv6 && len(all) <= mostKept {
			all = append(all, kept(connection))
		}
	}
	all = append(all,
		rule{action: tunnel, protocol: protocolUDP, port: dnsPort}, // C2, K4
		rule{action: tunnel, protocol: protocolTCP, port: dnsPort},
	)
	to := func(action action, ranges ...string) {
		for _, one := range ranges {
			all = append(all, rule{action: action, to: netip.MustParsePrefix(one)})
		}
	}
	// What is on the home network stays there (C4, C8). A network may only
	// claim these addresses for itself, whatever routes it hands out, so it
	// can't lead anything else around the tunnel (K4).
	if overIPv6 {
		to(neighbors, "fc00::/7", "fe80::/10")
	} else {
		to(network, "224.0.0.0/4", "255.255.255.255/32")
		for _, page := range rules.BlockPages() { // C6
			all = append(all, rule{action: tunnel, to: netip.PrefixFrom(page, page.BitLen())})
		}
		to(neighbors, "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "169.254.0.0/16")
	}
	return append(all, rule{action: tunnel}, rule{action: end})
}

// kept is the rule that leaves a connection where it was. In the tunnel, which
// doesn't know it, it would break.
func kept(connection owner.Connection) rule {
	destination := connection.Destination.Addr()
	return rule{
		action: skip, protocol: protocolTCP, port: connection.Destination.Port(),
		to: netip.PrefixFrom(destination, destination.BitLen()), from: connection.Source,
	}
}
