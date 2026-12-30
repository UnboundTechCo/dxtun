package owner

import (
	"encoding/binary"
	"net/netip"
)

// What Linux is asked about sockets and answers (sock_diag(7)). Ports and
// addresses are in network byte order, the rest in that of the computer.
const (
	requestSize = 56 // struct inet_diag_req_v2
	answerSize  = 72 // struct inet_diag_msg

	familyIPv4  = 2
	familyIPv6  = 10
	protocolTCP = 6
	protocolUDP = 17

	anyState    = ^uint32(0)
	established = uint32(1) << 1
	noCookie    = ^uint32(0)
)

// question asks for sockets of protocol in one of states: for the one between
// source and destination, or for all when these are not valid.
func question(family, protocol byte, states uint32, source, destination netip.AddrPort) []byte {
	request := make([]byte, 0, requestSize)
	request = append(request, family, protocol, 0, 0)
	request = binary.NativeEndian.AppendUint32(request, states)
	request = binary.BigEndian.AppendUint16(request, source.Port())
	request = binary.BigEndian.AppendUint16(request, destination.Port())
	for _, address := range []netip.Addr{source.Addr(), destination.Addr()} {
		field := [16]byte{}
		copy(field[:], address.AsSlice())
		request = append(request, field[:]...)
	}
	request = binary.NativeEndian.AppendUint32(request, 0) // any interface
	request = binary.NativeEndian.AppendUint32(request, noCookie)
	return binary.NativeEndian.AppendUint32(request, noCookie)
}

// socket is what an answer says of one.
type socket struct {
	Connection
	user, inode uint32
}

func socketIn(answer []byte) (socket, bool) {
	if len(answer) < answerSize {
		return socket{}, false
	}
	const ports, source, destination, user, inode = 4, 8, 24, 64, 68
	address := func(at int) netip.Addr {
		if answer[0] == familyIPv4 {
			return netip.AddrFrom4([4]byte(answer[at:]))
		}
		return netip.AddrFrom16([16]byte(answer[at:])).Unmap()
	}
	port := func(at int) uint16 { return binary.BigEndian.Uint16(answer[at:]) }
	return socket{
		Connection: Connection{
			Source:      netip.AddrPortFrom(address(source), port(ports)),
			Destination: netip.AddrPortFrom(address(destination), port(ports+2)),
		},
		user:  binary.NativeEndian.Uint32(answer[user:]),
		inode: binary.NativeEndian.Uint32(answer[inode:]),
	}, true
}
