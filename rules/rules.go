// Package rules says where a connection goes, in the fixed order of
// requirement C. The numbers here are its lines.
package rules

import (
	"net/netip"
	"slices"

	"github.com/UnboundTechCo/dxtun/split"
)

// Way is where a connection goes.
type Way int

const (
	// Proxy sends it through the core.
	Proxy Way = iota
	// Direct sends it outside the tunnel.
	Direct
	// Refuse answers it with a refusal at once.
	Refuse
	// AskName says that its name decides, and that nobody knows it yet.
	AskName
)

// Rules are the rules of one tunnel.
type Rules struct {
	// Own are the core's own programs. Without them nobody has to find out
	// whose a connection is.
	Own *split.Apps
	// DNS are the addresses the system was told to ask for names.
	DNS []netip.Addr
	// Split is what the user chose.
	Split split.Split
}

// Flow is what is known about a connection.
type Flow struct {
	Destination netip.AddrPort
	// App is the path of the program that opened it, "" when unknown.
	App string
	// Names are the names known for the address.
	Names []string
	// Last says that no better name will come.
	Last bool
}

// NeedsApp tells whether the program behind a connection matters.
func (r *Rules) NeedsApp() bool {
	return r.Own != nil || r.Split.Apps != nil
}

// IsOwn tells whether app is one of the core's own programs.
func (r *Rules) IsOwn(app string) bool {
	return r.Own != nil && r.Own.Contains(app)
}

// Decide says where flow goes. DNS (2) is answered before anyone asks here.
func (r *Rules) Decide(flow Flow) Way {
	address := flow.Destination.Addr()
	switch {
	case r.IsOwn(flow.App): // 1
		return Direct
	case slices.Contains(r.DNS, address): // 3
		return Refuse
	case address.Is6():
		if IsLocal(address) { // 4
			return Direct
		}
		return Refuse // 5
	case slices.Contains(BlockPages(), address): // 6
		return Proxy
	}
	switch r.Split.Match(flow.App, address, flow.Names, flow.Last) { // 7
	case split.Direct:
		return Direct
	case split.NeedsName:
		return AskName
	}
	if IsLocal(address) { // 8
		return Direct
	}
	return Proxy // 9
}

// IsLocal tells whether address can only be on the network the device is on.
func IsLocal(address netip.Addr) bool {
	return address.IsPrivate() || address.IsLoopback() || address.IsLinkLocalUnicast() ||
		address.IsMulticast() || address == broadcast
}

var broadcast = netip.AddrFrom4([4]byte{255, 255, 255, 255})

// BlockPages are the addresses that a national filter answers with. They look
// private, but what was meant is a site out in the world.
func BlockPages() []netip.Addr {
	return []netip.Addr{
		netip.AddrFrom4([4]byte{10, 10, 34, 34}),
		netip.AddrFrom4([4]byte{10, 10, 34, 35}),
		netip.AddrFrom4([4]byte{10, 10, 34, 36}),
	}
}
