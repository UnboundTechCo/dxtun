package socket

import (
	"net"
	"net/netip"
)

// Send sends a datagram, or loses it when that fails, as the network does.
func Send(conn *net.UDPConn, destination netip.AddrPort, payload []byte) {
	conn.WriteToUDPAddrPort(payload, destination)
}
