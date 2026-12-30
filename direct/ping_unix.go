//go:build unix

package direct

import (
	"bytes"
	"context"
	"errors"
	"net"
	"net/netip"
	"os"

	"golang.org/x/sys/unix"
)

// CanPing tells whether Ping works on this system.
const CanPing = true

// longestHeader is that of an IPv4 packet, which a raw socket brings along.
const longestHeader = 60

// Ping sends message, an echo request (RFC 792, RFC 4443), to destination and
// gives the reply.
func (d Direct) Ping(ctx context.Context, destination netip.Addr, message []byte) ([]byte, error) {
	conn, err := d.pingSocket(destination.Is6())
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	defer context.AfterFunc(ctx, func() { conn.Close() })()
	var to net.Addr = net.UDPAddrFromAddrPort(netip.AddrPortFrom(destination, 0))
	same := sequenceAt // the system may change the identifier
	if _, raw := conn.(*net.IPConn); raw {
		to, same = &net.IPAddr{IP: destination.AsSlice()}, identifierAt
	}
	if _, err := conn.WriteTo(message, to); err != nil {
		return nil, err
	}
	kind := byte(echoReply)
	if destination.Is6() {
		kind = echoReplyV6
	}
	buffer := make([]byte, longestHeader+len(message)+1)
	for {
		size, _, err := conn.ReadFrom(buffer)
		if err != nil {
			return nil, err
		}
		reply := buffer[:size]
		// The replies to other programs may come too.
		if size == len(message) && reply[0] == kind && bytes.Equal(reply[same:], message[same:]) {
			copy(reply[identifierAt:sequenceAt], message[identifierAt:sequenceAt])
			return reply, nil
		}
	}
}

// pingSocket is a datagram socket for pings, which most of these systems give
// to every program. Some Linux distributions give it to none, not even to an
// administrator's. That one gets a raw socket.
func (d Direct) pingSocket(overIPv6 bool) (net.PacketConn, error) {
	network, family, protocol := "udp4", unix.AF_INET, unix.IPPROTO_ICMP
	if overIPv6 {
		network, family, protocol = "udp6", unix.AF_INET6, unix.IPPROTO_ICMPV6
	}
	descriptor, err := unix.Socket(family, unix.SOCK_DGRAM, protocol)
	if errors.Is(err, unix.EACCES) {
		descriptor, err = unix.Socket(family, unix.SOCK_RAW, protocol)
	}
	if err != nil {
		return nil, err
	}
	unix.CloseOnExec(descriptor)
	file := os.NewFile(uintptr(descriptor), "ping")
	defer file.Close()
	if err := d.prepare(network, uintptr(descriptor)); err != nil {
		return nil, err
	}
	if err := withoutHeader(descriptor, overIPv6); err != nil {
		return nil, err
	}
	return net.FilePacketConn(file)
}
