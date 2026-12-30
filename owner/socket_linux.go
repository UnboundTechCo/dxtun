//go:build linux && !android

package owner

import (
	"net/netip"

	"github.com/vishvananda/netlink/nl"
	"golang.org/x/sys/unix"
)

// socketOf finds the socket of a connection by its two ends.
func socketOf(network string, source, destination netip.AddrPort) (socket, error) {
	family, protocol := byte(familyIPv4), byte(protocolTCP)
	if source.Addr().Is6() {
		family = familyIPv6
	}
	if network == "udp" {
		// For UDP Linux looks from the other side: who gets a datagram that
		// comes from there to here.
		protocol = protocolUDP
		source, destination = destination, source
	}
	found, err := ask(0, question(family, protocol, anyState, source, destination))
	if err != nil || len(found) == 0 {
		return socket{}, err
	}
	return found[0], nil
}

// ask asks the kernel, flags being those of netlink(7).
func ask(flags int, question []byte) ([]socket, error) {
	request := nl.NewNetlinkRequest(nl.SOCK_DIAG_BY_FAMILY, flags)
	request.AddRawData(question)
	answers, err := request.Execute(unix.NETLINK_INET_DIAG, nl.SOCK_DIAG_BY_FAMILY)
	if err != nil {
		return nil, err
	}
	var sockets []socket
	for _, answer := range answers {
		if found, ok := socketIn(answer); ok {
			sockets = append(sockets, found)
		}
	}
	return sockets, nil
}

// Connections are the TCP connections to other computers that programs have
// open, those whose path isTheirs is true for.
func Connections(isTheirs func(path string) bool) []Connection {
	inodes := map[uint32]bool{}
	for _, process := range all() {
		if isTheirs(program(process)) {
			for _, name := range open(process) {
				inodes[inodeOf(name)] = true
			}
		}
	}
	var connections []Connection
	for _, family := range []byte{familyIPv4, familyIPv6} {
		sockets, err := ask(unix.NLM_F_DUMP, question(family, protocolTCP, established, netip.AddrPort{}, netip.AddrPort{}))
		if err != nil {
			continue
		}
		for _, found := range sockets {
			if found.inode != 0 && inodes[found.inode] && !found.Destination.Addr().IsLoopback() {
				connections = append(connections, found.Connection)
			}
		}
	}
	return connections
}
