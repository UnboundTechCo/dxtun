package adapter

import (
	"fmt"
	"net/netip"
	"strings"

	"github.com/UnboundTechCo/dxtun/owner"
)

// ours is, on Linux, the number of the tunnel's table of routes and the mark
// of the sockets outside the tunnel. No other program should use it.
const ours = 0xdef

// marks is a table for nft(8) that gives what arrives for our own sockets, and
// for the connections that are kept, the mark of these sockets.
//
// A firewall may drop what arrives at another interface than the one that its
// sender would be reached over, as firewalld can with IPv6. It asks for that
// way with the mark of the packet. Without one the way is the tunnel's.
func marks(name string, keep []owner.Connection) string {
	var text strings.Builder
	// A table can only be deleted when it is there. After this it is new.
	fmt.Fprintf(&text, "add table inet %[1]s\ndelete table inet %[1]s\ntable inet %[1]s {\n", name)
	text.WriteString("\tchain arriving {\n\t\ttype filter hook prerouting priority -150; policy accept;\n")
	fmt.Fprintf(&text, "\t\tsocket mark %#[1]x meta mark set %#[1]x\n", ours)
	for _, connection := range keep {
		from, to := plain(connection.Destination), plain(connection.Source)
		ip := "ip"
		if from.Addr().Is6() {
			ip = "ip6"
		}
		fmt.Fprintf(&text, "\t\t%[1]s saddr %[2]s tcp sport %[3]d %[1]s daddr %[4]s tcp dport %[5]d meta mark set %#[6]x\n",
			ip, from.Addr(), from.Port(), to.Addr(), to.Port(), ours)
	}
	text.WriteString("\t}\n}\n")
	return text.String()
}

// plain is address in the form that nft reads.
func plain(address netip.AddrPort) netip.AddrPort {
	return netip.AddrPortFrom(address.Addr().Unmap().WithZone(""), address.Port())
}
