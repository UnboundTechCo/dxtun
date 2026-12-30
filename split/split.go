// Package split matches connections with what the user took out of the tunnel,
// or put into it alone: names, addresses, countries and apps.
package split

import "net/netip"

// Mode is what a match means.
type Mode int

const (
	// Off is no split: everything goes through the tunnel.
	Off Mode = iota
	// Exclude sends what fits any rule direct.
	Exclude
	// Only sends what fits no rule direct, for apps and for addresses each
	// on its own.
	Only
)

// Addresses is a set of addresses, such as a country's.
type Addresses interface {
	Contains(address netip.Addr) bool
}

// Names is a set of host names. The names it is asked for are in small
// letters and have no dot at the end.
type Names interface {
	Contains(name string) bool
}

// Split is the rules of one tunnel. An empty one is Off.
type Split struct {
	Mode      Mode
	Addresses []Addresses
	Names     []Names
	// Apps is nil where the system itself splits by app, or no rule does.
	Apps *Apps
}

// Answer is what the split says about a connection.
type Answer int

const (
	// Stays: the split does not send it direct.
	Stays Answer = iota
	// Direct: it leaves outside the tunnel.
	Direct
	// NeedsName: the name decides, and it is not known.
	NeedsName
)

// Match judges a connection by the program that opened it, its address and
// the names known for that address. last says that no better name will come:
// then the answer is never NeedsName.
func (s *Split) Match(app string, address netip.Addr, names []string, last bool) Answer {
	switch s.Mode {
	case Exclude:
		if s.Apps != nil && s.Apps.Contains(app) || s.listed(address) {
			return Direct
		}
		return s.byName(names, last, Direct, Stays)
	case Only:
		if s.Apps != nil && !s.Apps.Contains(app) {
			return Direct
		}
		if len(s.Addresses)+len(s.Names) == 0 || s.listed(address) {
			return Stays
		}
		return s.byName(names, last, Stays, Direct)
	}
	return Stays
}

// byName answers fits when all of the names are listed and not when none is.
func (s *Split) byName(names []string, last bool, fits, not Answer) Answer {
	if len(s.Names) == 0 {
		return not
	}
	listed := 0
	for _, name := range names {
		if s.Listed(name) {
			listed++
		}
	}
	switch {
	case len(names) > 0 && listed == len(names):
		return fits
	case len(names) > 0 && listed == 0, last:
		return not
	}
	return NeedsName
}

// Listed tells whether a rule names name.
func (s *Split) Listed(name string) bool {
	for _, set := range s.Names {
		if set.Contains(name) {
			return true
		}
	}
	return false
}

func (s *Split) listed(address netip.Addr) bool {
	for _, set := range s.Addresses {
		if set.Contains(address) {
			return true
		}
	}
	return false
}

// LookUpDirect tells whether name is asked from the network the device is on:
// the names that an Exclude split sends direct (E2).
func (s *Split) LookUpDirect(name string) bool {
	return s.Mode == Exclude && s.Listed(name)
}
