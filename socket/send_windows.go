package socket

import (
	"net"
	"net/netip"
)

// Send sends a datagram, or loses it when that fails, as the network does.
func Send(conn *net.UDPConn, destination netip.AddrPort, payload []byte) {
	conn.WriteToUDPAddrPort(payload, destination)
}

// burst is how many bytes of datagrams may wait at a socket until we take them.
// Windows would have 64 KB wait and lose the rest. A frame of a game that is
// streamed is larger, and all of it comes at once.
const burst = 1 << 20

// ready makes conn ready for bursts.
func ready(conn *net.UDPConn) error { return conn.SetReadBuffer(burst) }
