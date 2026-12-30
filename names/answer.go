package names

import (
	"encoding/binary"
	"net/netip"
	"time"
)

// answer is a DNS message that answers a lookup, with what is worth knowing
// from it.
type answer struct {
	message   []byte
	addresses []netip.Addr
	// ttls are where its times to live stand; keep is for how long it counts,
	// 0 when it is not to be kept.
	ttls []uint16
	keep time.Duration
}

// longestKept is the most an answer counts, whatever it says.
const longestKept = 24 * time.Hour

// parseAnswer reads message if it answers q.
func parseAnswer(message []byte, q query) (*answer, bool) {
	if len(message) < HeaderSize || len(message) > 1<<16-1 || number(message, 2)&flagResponse == 0 {
		return nil, false
	}
	code := number(message, 2) & maskCode
	if number(message, 4) == 0 && code != codeSuccess {
		// A resolver that refuses may leave the question out.
		return &answer{message: q.reply(code, nil, 0)}, true
	}
	if number(message, 4) != 1 {
		return nil, false
	}
	name, at, ok := readName(message, HeaderSize)
	if !ok || at+4 > len(message) || name != q.name || number(message, at) != q.kind {
		return nil, false
	}
	a := &answer{message: message}
	counts := message[6:HeaderSize]
	answers := int(number(counts, 0))
	seen, least := 0, uint32(longestKept/time.Second)
	all := answers + int(number(counts, 2)) + int(number(counts, 4))
	ok = eachRecord(message, at+4, all, func(r record) {
		seen++
		if r.kind == kindOPT {
			return // its time to live is something else
		}
		a.ttls = append(a.ttls, uint16(r.ttlAt))
		least = min(least, r.ttl)
		if r.kind == kindSOA && seen > answers && len(r.data) >= 4 {
			// How long "there is none" counts (RFC 2308, section 5).
			least = min(least, binary.BigEndian.Uint32(r.data[len(r.data)-4:]))
		}
		if r.kind == kindA && r.class == classIN && seen <= answers && len(r.data) == 4 {
			a.addresses = append(a.addresses, netip.AddrFrom4([4]byte(r.data)))
		}
	})
	if !ok {
		return nil, false
	}
	if len(a.ttls) > 0 && (code == codeSuccess || code == codeNoName) && number(message, 2)&flagTruncated == 0 {
		a.keep = time.Duration(least) * time.Second
	}
	return a, true
}

// to is the answer for q, which asked the same maybe a while later: with its
// number, its way to write the name, and the time that is left.
func (a *answer) to(q query, later time.Duration) []byte {
	message := append([]byte(nil), a.message...)
	copy(message, q.message[:2])
	copy(message[HeaderSize:], q.message[HeaderSize:q.end])
	passed := uint32(later / time.Second)
	for _, at := range a.ttls {
		left := binary.BigEndian.Uint32(message[at:])
		binary.BigEndian.PutUint32(message[at:], left-min(left, passed))
	}
	return message
}

// reply is an answer to q of our own: a code, and addresses that count for ttl.
func (q query) reply(code uint16, addresses []netip.Addr, ttl uint32) []byte {
	message := append([]byte(nil), q.message[:q.end]...)
	flags := number(message, 2)&flagRecursion | flagResponse | flagAvailable | code
	binary.BigEndian.PutUint16(message[2:], flags)
	copy(message[4:], []byte{0, 1, 0, byte(len(addresses)), 0, 0, 0, 0})
	for _, address := range addresses {
		ip := address.As4()
		message = append(message, 0xc0, HeaderSize, 0, kindA, 0, classIN)
		message = binary.BigEndian.AppendUint32(message, ttl)
		message = append(append(message, 0, 4), ip[:]...)
	}
	return message
}

// fit is message, or when it is larger than q takes over UDP, what makes the
// app ask again over TCP.
func (q query) fit(message []byte) []byte {
	if len(message) <= q.udpSize {
		return message
	}
	short := q.reply(number(message, 2)&maskCode, nil, 0)
	binary.BigEndian.PutUint16(short[2:], number(short, 2)|flagTruncated)
	return short
}
