//go:build unix

package socket

import (
	"net"
	"net/netip"

	"golang.org/x/sys/unix"
)

// Send sends a datagram, or loses it when the socket can't take it now: a
// sender that waited would hold up every other connection, and the network
// loses datagrams too. So it always answers true: the datagram is dealt with.
func Send(conn *net.UDPConn, destination netip.AddrPort, payload []byte) (taken bool) {
	raw, err := conn.SyscallConn()
	if err != nil {
		return true
	}
	var to unix.Sockaddr
	if address := destination.Addr(); address.Is4() {
		to = &unix.SockaddrInet4{Port: int(destination.Port()), Addr: address.As4()}
	} else {
		to = &unix.SockaddrInet6{Port: int(destination.Port()), Addr: address.As16()}
	}
	raw.Write(func(descriptor uintptr) (done bool) {
		for unix.Sendto(int(descriptor), payload, 0, to) == unix.EINTR {
		}
		return true
	})
	return true
}
