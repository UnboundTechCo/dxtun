// Package adapter opens the VPN interface of a Windows or Linux computer and
// leads the traffic of the whole system into it (B6). Everywhere else the app
// does that.
//
// On Windows it needs the library of the wintun driver, as the file wintun.dll
// beside the program.
package adapter

import (
	"errors"
	"net/netip"
	"slices"

	"github.com/UnboundTechCo/dxtun/owner"
)

// Options say what the interface is like.
type Options struct {
	// Name is what the system calls it, and MTU the size of its packets.
	Name string
	MTU  int
	// Addresses are its own. Without an IPv6 one it takes no IPv6 (K3).
	Addresses []netip.Prefix
	// DNS are the servers that the system asks for names from now on. They
	// are behind the interface.
	DNS []netip.Addr
	// Keep are connections of the core from before, which stay outside.
	// Windows leaves all of those where they are by itself.
	Keep []owner.Connection
	// Ahead has Windows run this whole program before others that are busy, until
	// the interface is closed. Without it a game that uses every processor holds
	// up its own packets: they wait here for a processor too. They also do in a
	// core that is another program, which has to raise itself (SetPriorityClass).
	// On Linux Ahead does nothing.
	Ahead bool
}

var errNoServers = errors.New("the network has no DNS server that can be asked")

func (o Options) hasIPv6() bool {
	return slices.ContainsFunc(o.Addresses, func(address netip.Prefix) bool { return address.Addr().Is6() })
}

// others are the servers that can be asked on the network: not the ones behind
// the interface, and none on this computer. One of those would only pass the
// question on, into the tunnel.
func (o Options) others(servers []netip.Addr) []netip.Addr {
	return slices.DeleteFunc(slices.Clone(servers), func(server netip.Addr) bool {
		server = server.Unmap()
		return !server.IsValid() || server.IsLoopback() || server.IsUnspecified() || slices.Contains(o.DNS, server)
	})
}
