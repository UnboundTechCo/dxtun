package names

import (
	"encoding/binary"
	"strings"
)

// The parts of a DNS message (RFC 1035, section 4) and the numbers in them.
const (
	// HeaderSize is how many bytes every message begins with.
	HeaderSize = 12

	flagResponse  = 1 << 15
	flagTruncated = 1 << 9
	flagRecursion = 1 << 8
	flagAvailable = 1 << 7
	maskOpcode    = 0xf << 11
	maskCode      = 0xf

	codeSuccess = 0
	codeFailure = 2 // SERVFAIL
	codeNoName  = 3 // NXDOMAIN

	kindA     = 1
	kindSOA   = 6
	kindAAAA  = 28
	kindOPT   = 41
	kindSVCB  = 64
	kindHTTPS = 65
	classIN   = 1

	// leastUDP is what every client takes over UDP; more it says with EDNS
	// (RFC 6891).
	leastUDP = 512
	longest  = 255 // bytes of a name
)

// question is what a lookup asks for.
type question struct {
	name        string // in small letters, without a dot at the end
	kind, class uint16
	// checks says that the client wants signatures (DNSSEC), which makes
	// other answers.
	checks bool
}

// query is a lookup that an app sent.
type query struct {
	question
	message []byte
	end     int // where the question ends in message
	udpSize int // the largest answer the app takes over UDP
}

// MayBeLookup tells whether a message that starts with these HeaderSize bytes
// can be a lookup of one name.
func MayBeLookup(start []byte) bool {
	const questions, answers, authorities = 4, 6, 8
	return len(start) >= HeaderSize && number(start, 2)&(flagResponse|maskOpcode) == 0 &&
		number(start, questions) == 1 && number(start, answers) == 0 && number(start, authorities) == 0
}

// parseQuery reads message if it is a lookup of one name.
func parseQuery(message []byte) (query, bool) {
	q := query{message: message, udpSize: leastUDP}
	if !MayBeLookup(message) {
		return q, false
	}
	name, at, ok := readName(message, HeaderSize)
	if !ok || at+4 > len(message) {
		return q, false
	}
	q.name, q.kind, q.class, q.end = name, number(message, at), number(message, at+2), at+4
	ok = eachRecord(message, q.end, int(number(message, 10)), func(r record) {
		if r.kind == kindOPT {
			q.udpSize = max(int(r.class), leastUDP)
			q.checks = r.ttl&(1<<15) != 0
		}
	})
	return q, ok
}

func number(bytes []byte, at int) uint16 { return binary.BigEndian.Uint16(bytes[at:]) }

// readName reads the name at an offset, small letters, and gives the offset
// after it.
func readName(message []byte, at int) (name string, next int, ok bool) {
	var text strings.Builder
	for jumps := 0; ; {
		if at >= len(message) {
			return "", 0, false
		}
		size := int(message[at])
		switch {
		case size == 0:
			if jumps == 0 {
				next = at + 1
			}
			return strings.ToLower(text.String()), next, true
		case size&0xc0 == 0xc0: // the rest stands elsewhere
			if at+2 > len(message) || jumps > 32 {
				return "", 0, false
			}
			if jumps == 0 {
				next = at + 2
			}
			jumps++
			at = int(number(message, at) & 0x3fff)
		case size > 63 || at+1+size > len(message) || text.Len()+1+size > longest:
			return "", 0, false
		default:
			if text.Len() > 0 {
				text.WriteByte('.')
			}
			text.Write(message[at+1 : at+1+size])
			at += 1 + size
		}
	}
}

// record is one resource record.
type record struct {
	kind, class uint16
	ttl         uint32
	ttlAt       int // where in the message its time to live stands
	data        []byte
}

// eachRecord visits count records from an offset on, and tells whether the
// message holds them all.
func eachRecord(message []byte, at, count int, visit func(record)) bool {
	for range count {
		_, next, ok := readName(message, at)
		if !ok || next+10 > len(message) {
			return false
		}
		size := int(number(message, next+8))
		if next+10+size > len(message) {
			return false
		}
		visit(record{
			kind: number(message, next), class: number(message, next+2),
			ttl: binary.BigEndian.Uint32(message[next+4:]), ttlAt: next + 4,
			data: message[next+10 : next+10+size],
		})
		at = next + 10 + size
	}
	return true
}
