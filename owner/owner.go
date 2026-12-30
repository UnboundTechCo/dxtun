// Package owner finds the program behind a connection of this computer. On
// Windows and Linux the tunnel needs it: the core's own programs have to stay
// out of it, and users may split by program (K1, G5).
package owner

import "net/netip"

// Connection is a TCP connection between this computer and another.
type Connection struct {
	Source, Destination netip.AddrPort
}
