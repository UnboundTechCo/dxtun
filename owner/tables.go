package owner

import (
	"encoding/binary"
	"iter"
	"net/netip"
)

// How Windows lists its sockets: a count of 4 bytes, and then that many rows
// (tcpmib.h, udpmib.h). Addresses and ports are in network byte order, the
// rest in that of the computer.

// row says where in one things stand. remote is 0 for UDP, where Windows only
// knows this side.
type row struct {
	size                                     int
	local, port, remote, remotePort, process int
	overIPv6                                 bool
}

var (
	rowTCP   = row{size: 24, local: 4, port: 8, remote: 12, remotePort: 16, process: 20}
	rowTCPv6 = row{size: 56, local: 0, port: 20, remote: 24, remotePort: 44, process: 52, overIPv6: true}
	rowUDP   = row{size: 12, local: 0, port: 4, process: 8}
	rowUDPv6 = row{size: 28, local: 0, port: 20, process: 24, overIPv6: true}
)

// entry is what a row says.
type entry struct {
	source, destination netip.AddrPort
	process             uint32
}

func (r row) entries(table []byte) iter.Seq[entry] {
	return func(yield func(entry) bool) {
		if len(table) < 4 {
			return
		}
		count := int(binary.NativeEndian.Uint32(table))
		for at := 4; count > 0 && at+r.size <= len(table); count, at = count-1, at+r.size {
			line := table[at : at+r.size]
			found := entry{source: r.address(line, r.local, r.port), process: binary.NativeEndian.Uint32(line[r.process:])}
			if r.remote != 0 {
				found.destination = r.address(line, r.remote, r.remotePort)
			}
			if !yield(found) {
				return
			}
		}
	}
}

func (r row) address(line []byte, at, port int) netip.AddrPort {
	address := netip.AddrFrom4([4]byte(line[at:]))
	if r.overIPv6 {
		address = netip.AddrFrom16([16]byte(line[at:])).Unmap()
	}
	return netip.AddrPortFrom(address, binary.BigEndian.Uint16(line[port:]))
}

// ownerIn gives the process that has the connection. A UDP socket that takes
// datagrams at every address counts only when none has just this one.
func (r row) ownerIn(table []byte, source, destination netip.AddrPort) (process uint32, found bool) {
	for entry := range r.entries(table) {
		if entry.source.Port() != source.Port() {
			continue
		}
		exact := entry.source.Addr() == source.Addr()
		switch {
		case r.remote != 0:
			if exact && entry.destination == destination {
				return entry.process, true
			}
		case exact:
			return entry.process, true
		case entry.source.Addr().IsUnspecified():
			process, found = entry.process, true
		}
	}
	return process, found
}
