package owner

import (
	"encoding/binary"
	"net/netip"
	"testing"
)

// tableOf lists entries the way Windows does.
func tableOf(r row, entries ...entry) []byte {
	table := binary.NativeEndian.AppendUint32(nil, uint32(len(entries)))
	put := func(line []byte, at, port int, address netip.AddrPort) {
		if r.overIPv6 {
			wide := address.Addr().As16()
			copy(line[at:], wide[:])
		} else {
			copy(line[at:], address.Addr().AsSlice())
		}
		binary.BigEndian.PutUint16(line[port:], address.Port())
	}
	for _, e := range entries {
		line := make([]byte, r.size)
		put(line, r.local, r.port, e.source)
		if r.remote != 0 {
			put(line, r.remote, r.remotePort, e.destination)
		}
		binary.NativeEndian.PutUint32(line[r.process:], e.process)
		table = append(table, line...)
	}
	return table
}

// K1, K2: the process of a connection is found, also when its socket speaks
// both IPv4 and IPv6 and stands among the IPv6 ones.
func TestOwnerIn(t *testing.T) {
	at := netip.MustParseAddrPort
	source, server, other := at("172.18.0.1:40000"), at("93.184.216.34:443"), at("93.184.216.35:443")
	mapped := netip.AddrPortFrom(netip.AddrFrom16(source.Addr().As16()), source.Port())
	for _, test := range []struct {
		what    string
		row     row
		entries []entry
		want    uint32
	}{
		{"TCP", rowTCP, []entry{{source, other, 1}, {source, server, 2}}, 2},
		{"TCP of a socket for both", rowTCPv6, []entry{{mapped, server, 3}}, 3},
		{"TCP to somewhere else", rowTCP, []entry{{source, other, 1}}, 0},
		{"UDP", rowUDP, []entry{{at("0.0.0.0:40000"), at("0.0.0.0:0"), 4}}, 4},
		{"UDP, the exact one counts", rowUDP, []entry{{source, at("0.0.0.0:0"), 5}, {at("0.0.0.0:40000"), at("0.0.0.0:0"), 4}}, 5},
		{"UDP on another address", rowUDP, []entry{{at("192.168.1.5:40000"), at("0.0.0.0:0"), 6}}, 0},
		{"UDP on another port", rowUDP, []entry{{at("0.0.0.0:40001"), at("0.0.0.0:0"), 6}}, 0},
		{"UDP of a socket for both", rowUDPv6, []entry{{at("[::]:40000"), at("[::]:0"), 7}}, 7},
	} {
		table := tableOf(test.row, test.entries...)
		if got, found := test.row.ownerIn(table, source, server); got != test.want || found != (test.want != 0) {
			t.Errorf("%s: %d, %v, want %d", test.what, got, found, test.want)
		}
		// Windows may have left room, or cut the table short.
		test.row.ownerIn(append(table, 1, 2, 3), source, server)
		test.row.ownerIn(table[:len(table)-1], source, server)
	}
	if _, found := rowTCP.ownerIn(nil, source, server); found {
		t.Error("found an owner in nothing")
	}
}
