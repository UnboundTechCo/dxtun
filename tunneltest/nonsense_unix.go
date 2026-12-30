//go:build unix

package tunneltest

import (
	"encoding/binary"
	"math/rand/v2"
	"net/netip"
)

// Put puts a packet on the wire, as an app with a socket of its own kind does.
func (p *Phone) Put(packet []byte) {
	if headerSize() > 0 {
		packet = append([]byte{0, 0, 0, family(packet)}, packet...)
	}
	p.wire.Write(packet)
}

// Nonsense makes a packet that no sane system sends: one of the usual kinds, with
// some of its bytes wrong or cut short. It goes to an address that only
// documents use (RFC 5737, RFC 3849), so whatever a tunnel makes of it, nothing
// reaches the network that the test runs on.
func Nonsense(r *rand.Rand) []byte {
	const (
		tcp, udp, icmp, icmpv6 = 6, 17, 1, 58
		hopByHop, piece        = 0, 44
	)
	body := make([]byte, 8+r.IntN(200))
	for i := range body {
		body[i] = byte(r.Uint32())
	}
	// Ports that no real app of the Phone has.
	binary.BigEndian.PutUint16(body, uint16(1+r.IntN(15000)))
	binary.BigEndian.PutUint16(body[2:], []uint16{7, 53, 80, 443}[r.IntN(4)])
	var packet []byte
	var address int // where the destination stands
	if r.IntN(4) > 0 {
		packet, address = make([]byte, 20, 300), 16
		packet[0], packet[8], packet[9] = 0x45, 64, []byte{tcp, tcp, udp, icmp}[r.IntN(4)]
		binary.BigEndian.PutUint16(packet[2:], uint16(20+len(body)))
		if r.IntN(3) == 0 { // a piece of a larger one
			binary.BigEndian.PutUint16(packet[6:], uint16(r.Uint32())&0x3fff)
		}
		copy(packet[12:], Address4.Addr().AsSlice())
	} else {
		packet, address = make([]byte, 40, 300), 24
		packet[0], packet[7], packet[6] = 0x60, 64, []byte{tcp, udp, icmpv6, hopByHop, piece}[r.IntN(5)]
		binary.BigEndian.PutUint16(packet[4:], uint16(len(body)))
		copy(packet[8:], Address6.Addr().AsSlice())
	}
	header := len(packet)
	if kind := packet[9]; header == 20 && kind == tcp && len(body) >= 20 {
		body[12] = byte(5+r.IntN(3)) << 4
		body[13] = []byte{2, 16, 17, 4, 18, 24}[r.IntN(6)] // SYN, ACK, FIN, RST and mixtures
	}
	packet = append(packet, body...)
	for range r.IntN(4) {
		packet[1+r.IntN(len(packet)-1)] = byte(r.Uint32())
	}
	if header == 20 {
		packet[0] = 0x40 | byte([]int{5, 5, 5, r.IntN(16)}[r.IntN(4)])
		copy(packet[address:], []byte{192, 0, 2, byte(r.Uint32())})
	} else {
		copy(packet[address:], []byte{0x20, 1, 0xd, 0xb8, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1})
	}
	return packet[:max(1, len(packet)-[]int{0, 0, 0, r.IntN(len(packet))}[r.IntN(4)])]
}

// Knock asks for a TCP connection to an IPv4 address and never says anything
// again, like an app whose network is gone by then.
func (p *Phone) Knock(port uint16, address string) {
	target := netip.MustParseAddrPort(address)
	const syn = 2
	packet := make([]byte, 40)
	packet[0], packet[3], packet[8], packet[9] = 0x45, 40, 64, 6
	// Not the Phone's own address, or it would say that nobody is there.
	copy(packet[12:], Address4.Addr().Next().Next().AsSlice())
	copy(packet[16:], target.Addr().AsSlice())
	binary.BigEndian.PutUint16(packet[20:], port)
	binary.BigEndian.PutUint16(packet[22:], target.Port())
	packet[32], packet[33] = 5<<4, syn
	p.Put(packet)
}
