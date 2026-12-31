package relay

import "encoding/binary"

const (
	recordHeader = 5
	// longestRecord is what TLS allows at most (RFC 5246, section 6.2.3).
	longestRecord = 1<<14 + 2048
)

// records follows the records of TLS (RFC 8446, section 5.1) in what a server
// sends. It looks at nothing but their lengths.
type records struct {
	other  bool // whether this is something else than TLS
	header [recordHeader]byte
	have   int // how much of header is there
	left   int // how much of the record is still to come
}

// whole takes the next bytes and tells whether a record ends with them. If not,
// the server has more to say. Something else than TLS doesn't tell, and counts
// as whole.
func (r *records) whole(bytes []byte) bool {
	for len(bytes) > 0 && !r.other {
		if r.left > 0 {
			here := min(r.left, len(bytes))
			r.left, bytes = r.left-here, bytes[here:]
			continue
		}
		here := copy(r.header[r.have:], bytes)
		r.have, bytes = r.have+here, bytes[here:]
		if r.have == recordHeader {
			kind, version := r.header[0], r.header[1]
			r.have, r.left = 0, int(binary.BigEndian.Uint16(r.header[3:]))
			r.other = kind < 20 || kind > 24 || version != 3 || r.left > longestRecord
		}
	}
	return r.other || r.have == 0 && r.left == 0
}
