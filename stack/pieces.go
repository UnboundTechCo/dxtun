package stack

import (
	"encoding/binary"
	"net/netip"
)

const (
	protocolFragment   = 44 // the IPv6 extension header for a piece
	fragmentHeaderSize = 8
)

// sendPieces sends a payload that is too large for one packet: RFC 791 for
// IPv4, RFC 8200, section 4.5, for IPv6. The app's system puts it together.
func (s *Stack) sendPieces(source, destination netip.Addr, protocol byte, payload []byte) error {
	header := ipv4HeaderSize
	if source.Is6() {
		header = ipv6HeaderSize + fragmentHeaderSize
	}
	// All but the last piece hold a multiple of 8 bytes.
	most := (int(s.link.MTU()) - header) &^ 7
	id := s.id.Add(1)
	for offset := 0; offset < len(payload); offset += most {
		piece := payload[offset:min(offset+most, len(payload))]
		more := offset+len(piece) < len(payload)
		frame := s.link.frame()
		*frame = append(*frame, make([]byte, header)...)
		packet := (*frame)[len(*frame)-header:]
		if source.Is6() {
			putIP(packet, source, destination, protocolFragment, fragmentHeaderSize+len(piece))
			putFragment(packet[ipv6HeaderSize:], protocol, offset, more, id)
		} else {
			putIP(packet, source, destination, protocol, len(piece))
			putFragmentV4(packet, offset, more, id)
		}
		*frame = append(*frame, piece...)
		err := s.link.device.Write(*frame)
		s.link.frames.Put(frame)
		if err != nil {
			return err
		}
	}
	return nil
}

// putFragmentV4 marks the packet as the piece at offset, and as not the last
// one when more follow.
func putFragmentV4(packet []byte, offset int, more bool, id uint32) {
	binary.BigEndian.PutUint16(packet[4:], uint16(id))
	field := uint16(offset / 8)
	if more {
		field |= 0x2000
	}
	binary.BigEndian.PutUint16(packet[6:], field)
	putIPv4Checksum(packet)
}

func putFragment(header []byte, protocol byte, offset int, more bool, id uint32) {
	field := uint16(offset)
	if more {
		field |= 1
	}
	header[0], header[1] = protocol, 0
	binary.BigEndian.PutUint16(header[2:], field)
	binary.BigEndian.PutUint32(header[4:], id)
}
