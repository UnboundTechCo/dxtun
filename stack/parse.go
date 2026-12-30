package stack

import (
	"encoding/binary"
	"net/netip"

	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/header"
	netstack "gvisor.dev/gvisor/pkg/tcpip/stack"
)

const (
	protocolICMP   = 1
	protocolUDP    = 17
	protocolICMPv6 = 58

	ipv4HeaderSize = 20
	ipv6HeaderSize = 40
	udpHeaderSize  = 8
	pingHeaderSize = 8

	pingRequest   = 8
	pingRequestV6 = 128
)

// parseIP gives what an IP packet carries when it is plain: whole, with no
// options and no extension headers. The stack takes care of all others.
func parseIP(packet []byte) (source, destination netip.Addr, protocol byte, payload []byte, ok bool) {
	if len(packet) == 0 {
		return
	}
	switch packet[0] >> 4 {
	case 4:
		if len(packet) < ipv4HeaderSize || packet[0] != 0x45 {
			return
		}
		size := int(binary.BigEndian.Uint16(packet[2:]))
		const moreOrOffset = 0x3fff
		if size < ipv4HeaderSize || size > len(packet) || binary.BigEndian.Uint16(packet[6:])&moreOrOffset != 0 {
			return
		}
		return netip.AddrFrom4([4]byte(packet[12:16])), netip.AddrFrom4([4]byte(packet[16:20])), packet[9], packet[ipv4HeaderSize:size], true
	case 6:
		if len(packet) < ipv6HeaderSize {
			return
		}
		size := ipv6HeaderSize + int(binary.BigEndian.Uint16(packet[4:]))
		if size > len(packet) {
			return
		}
		return netip.AddrFrom16([16]byte(packet[8:24])), netip.AddrFrom16([16]byte(packet[24:40])), packet[6], packet[ipv6HeaderSize:size], true
	}
	return
}

// parseUDP gives the datagram in packet, if it is a plain UDP one.
func parseUDP(packet []byte) (source, destination netip.AddrPort, payload []byte, ok bool) {
	from, to, protocol, body, plain := parseIP(packet)
	if !plain || protocol != protocolUDP || len(body) < udpHeaderSize {
		return
	}
	size := int(binary.BigEndian.Uint16(body[4:]))
	if size < udpHeaderSize || size > len(body) {
		return
	}
	source = netip.AddrPortFrom(from, binary.BigEndian.Uint16(body))
	destination = netip.AddrPortFrom(to, binary.BigEndian.Uint16(body[2:]))
	return source, destination, body[udpHeaderSize:size], true
}

// parsePing gives the ICMP message in packet, if it is a plain ping.
func parsePing(packet []byte) (source, destination netip.Addr, message []byte, ok bool) {
	source, destination, protocol, message, plain := parseIP(packet)
	if !plain || len(message) < pingHeaderSize || message[1] != 0 {
		return source, destination, nil, false
	}
	asked := protocol == protocolICMP && message[0] == pingRequest ||
		protocol == protocolICMPv6 && message[0] == pingRequestV6
	return source, destination, message, asked
}

// reassembled takes the UDP datagrams that arrived in pieces, or with IP
// options, once the stack has put them together.
func (s *Stack) reassembled(id netstack.TransportEndpointID, packet *netstack.PacketBuffer) bool {
	datagram := header.UDP(packet.TransportHeader().Slice())
	if len(datagram) < udpHeaderSize {
		return true
	}
	payload := packet.Data().AsRange().ToSlice()
	if size := int(datagram.Length()) - udpHeaderSize; size >= 0 && size < len(payload) {
		payload = payload[:size]
	}
	s.handler.Datagram(endpoint(id.RemoteAddress, id.RemotePort), endpoint(id.LocalAddress, id.LocalPort), payload)
	return true
}

// endpoint is an address and port of gVisor's in Go's form.
func endpoint(address tcpip.Address, port uint16) netip.AddrPort {
	plain, _ := netip.AddrFromSlice(address.AsSlice())
	return netip.AddrPortFrom(plain, port)
}
