package stack

import (
	"encoding/binary"
	"errors"
	"net/netip"

	"gvisor.dev/gvisor/pkg/tcpip/checksum"

	"github.com/UnboundTechCo/dxtun/device"
)

// Headroom is the room a datagram needs before its payload for Send.
const Headroom = device.Headroom + ipv6HeaderSize + udpHeaderSize

const timeToLive = 64

var (
	errTooLarge = errors.New("larger than a datagram can be")
	errMixed    = errors.New("from an IPv4 address to an IPv6 one, or the other way round")
)

// Send gives an app a datagram, as if source had sent it to destination, the
// app's socket. The payload is what follows the Headroom of frame, and the
// bytes before it are written over.
func (s *Stack) Send(source, destination netip.AddrPort, frame []byte) error {
	size := udpHeaderSize + len(frame) - Headroom
	switch {
	case size > device.MaxPacket-ipv4HeaderSize:
		return errTooLarge
	case source.Addr().Is4() != destination.Addr().Is4():
		return errMixed // no packet can be
	}
	datagram := frame[Headroom-udpHeaderSize:]
	binary.BigEndian.PutUint16(datagram, source.Port())
	binary.BigEndian.PutUint16(datagram[2:], destination.Port())
	binary.BigEndian.PutUint16(datagram[4:], uint16(size))
	datagram[6], datagram[7] = 0, 0
	sum := ^checksum.Checksum(datagram, pseudoHeader(source.Addr(), destination.Addr(), protocolUDP, size))
	if sum == 0 {
		sum = 0xffff // 0 would say that there is none
	}
	binary.BigEndian.PutUint16(datagram[6:], sum)
	return s.sendIP(source.Addr(), destination.Addr(), protocolUDP, frame, Headroom-udpHeaderSize)
}

// sendIP sends what is in frame from offset on, in pieces when it is larger
// than the interface takes. There has to be room for the headers before it.
func (s *Stack) sendIP(source, destination netip.Addr, protocol byte, frame []byte, offset int) error {
	header := ipv4HeaderSize
	if source.Is6() {
		header = ipv6HeaderSize
	}
	if header+len(frame)-offset > int(s.link.MTU()) {
		return s.sendPieces(source, destination, protocol, frame[offset:])
	}
	start := offset - header
	putIP(frame[start:], source, destination, protocol, len(frame)-offset)
	return s.link.device.Write(frame[start-device.Headroom:])
}

// putIP writes the IP header for size bytes of protocol to the start of
// packet.
func putIP(packet []byte, source, destination netip.Addr, protocol byte, size int) {
	if source.Is6() {
		from, to := source.As16(), destination.As16()
		copy(packet, []byte{0x60, 0, 0, 0})
		binary.BigEndian.PutUint16(packet[4:], uint16(size))
		packet[6], packet[7] = protocol, timeToLive
		copy(packet[8:], from[:])
		copy(packet[24:], to[:])
		return
	}
	from, to := source.As4(), destination.As4()
	const dontFragment = 0x40
	copy(packet, []byte{0x45, 0, 0, 0, 0, 0, dontFragment, 0, timeToLive, protocol, 0, 0})
	binary.BigEndian.PutUint16(packet[2:], uint16(ipv4HeaderSize+size))
	copy(packet[12:], from[:])
	copy(packet[16:], to[:])
	putIPv4Checksum(packet)
}

func putIPv4Checksum(packet []byte) {
	packet[10], packet[11] = 0, 0
	binary.BigEndian.PutUint16(packet[10:], ^checksum.Checksum(packet[:ipv4HeaderSize], 0))
}

// pseudoHeader is the sum over what UDP and ICMPv6 take from the IP header
// for their checksums.
func pseudoHeader(source, destination netip.Addr, protocol byte, size int) uint16 {
	sum := checksum.Checksum(source.AsSlice(), 0)
	sum = checksum.Checksum(destination.AsSlice(), sum)
	var rest [4]byte
	binary.BigEndian.PutUint16(rest[:], uint16(size))
	rest[3] = protocol
	return checksum.Checksum(rest[:], sum)
}
