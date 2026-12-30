package stack

import (
	"encoding/binary"
	"net/netip"

	"gvisor.dev/gvisor/pkg/tcpip/checksum"

	"github.com/UnboundTechCo/dxtun/device"
)

const (
	unreachable       = 3 // ICMP: destination unreachable
	portUnreachable   = 3
	unreachableV6     = 1 // the same in ICMPv6
	portUnreachableV6 = 4

	pingReply   = 0
	pingReplyV6 = 129

	icmpHeaderSize = 8
)

// Refuse tells the app at source that nothing takes its datagrams to
// destination: "port unreachable", which every system passes on to the app's
// socket as "connection refused" (C10).
func (s *Stack) Refuse(source, destination netip.AddrPort) error {
	// The message quotes the packet it is about, up to the ports, by which
	// the system finds the socket.
	header := ipv4HeaderSize
	if source.Addr().Is6() {
		header = ipv6HeaderSize
	}
	message := make([]byte, icmpHeaderSize+header+udpHeaderSize)
	message[0], message[1] = unreachable, portUnreachable
	if source.Addr().Is6() {
		message[0], message[1] = unreachableV6, portUnreachableV6
	}
	quoted := message[icmpHeaderSize:]
	putIP(quoted, source.Addr(), destination.Addr(), protocolUDP, udpHeaderSize)
	binary.BigEndian.PutUint16(quoted[header:], source.Port())
	binary.BigEndian.PutUint16(quoted[header+2:], destination.Port())
	binary.BigEndian.PutUint16(quoted[header+4:], udpHeaderSize)
	return s.sendICMP(destination.Addr(), source.Addr(), message)
}

// Pong answers a ping: message is the one that Handler.Ping got from source
// for destination, or what came back for it.
func (s *Stack) Pong(source, destination netip.Addr, message []byte) error {
	answer := append([]byte(nil), message...)
	answer[0] = pingReply
	if source.Is6() {
		answer[0] = pingReplyV6
	}
	return s.sendICMP(destination, source, answer)
}

// sendICMP sends message, whose checksum it fills in.
func (s *Stack) sendICMP(from, to netip.Addr, message []byte) error {
	protocol, sum := byte(protocolICMP), uint16(0)
	if from.Is6() {
		protocol = protocolICMPv6
		sum = pseudoHeader(from, to, protocol, len(message))
	}
	message[2], message[3] = 0, 0
	binary.BigEndian.PutUint16(message[2:], ^checksum.Checksum(message, sum))
	const offset = device.Headroom + ipv6HeaderSize
	return s.sendIP(from, to, protocol, append(make([]byte, offset), message...), offset)
}
