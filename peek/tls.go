package peek

import "encoding/binary"

const (
	recordHandshake  = 22
	clientHello      = 1
	extensionName    = 0
	nameKindHost     = 0
	recordHeaderSize = 5
)

// fromTLS reads the name from the start of a TLS connection. The first
// message may be spread over several records (RFC 8446, section 5.1).
func fromTLS(first []byte) (string, State) {
	var message []byte
	for rest := first; len(rest) > 0; {
		if rest[0] != recordHandshake || len(rest) > 1 && rest[1] != 3 {
			return "", None
		}
		if len(rest) < recordHeaderSize {
			break
		}
		size := int(binary.BigEndian.Uint16(rest[3:]))
		if size == 0 {
			return "", None
		}
		body := rest[recordHeaderSize:]
		message = append(message, body[:min(size, len(body))]...)
		if name, state := fromHello(message); state != NotYet {
			return name, state
		}
		rest = body[min(size, len(body)):]
	}
	return "", NotYet
}

// fromHello reads the name from a ClientHello, as far as it has arrived
// (RFC 8446, section 4.1.2, and RFC 6066, section 3).
func fromHello(message []byte) (string, State) {
	c := cursor{rest: message}
	head := c.take(4)
	if head == nil {
		return "", NotYet
	}
	if head[0] != clientHello {
		return "", None
	}
	whole := int(head[1])<<16 | int(head[2])<<8 | int(head[3])
	if len(c.rest) > whole {
		c.rest = c.rest[:whole]
	}
	complete := len(c.rest) == whole
	c.take(2 + 32)      // version, random
	c.take(c.number(1)) // session
	c.take(c.number(2)) // ciphers
	c.take(c.number(1)) // compressions
	c.take(2)           // size of the extensions
	for !c.short && len(c.rest) > 0 {
		kind, body := c.number(2), c.take(c.number(2))
		if kind != extensionName || body == nil {
			continue
		}
		entry := cursor{rest: body}
		entry.take(2) // size of the list
		if entry.number(1) != nameKindHost {
			return "", None
		}
		return host(string(entry.take(entry.number(2))))
	}
	if complete {
		return "", None
	}
	return "", NotYet
}

// cursor walks through bytes and notes when there are too few.
type cursor struct {
	rest  []byte
	short bool
}

// take gives the next size bytes, nil when there are fewer.
func (c *cursor) take(size int) []byte {
	if c.short || size < 0 || size > len(c.rest) {
		c.short = true
		return nil
	}
	taken := c.rest[:size:size]
	c.rest = c.rest[size:]
	return taken
}

// number gives the next size bytes as a number.
func (c *cursor) number(size int) int {
	value := 0
	for _, digit := range c.take(size) {
		value = value<<8 | int(digit)
	}
	return value
}

// largest is more than any number says that counts or places the bytes of a
// datagram.
const largest = 1 << 16

// varint gives the next number the way QUIC writes them: the first two bits
// are its length (RFC 9000, section 16). One that is too large is like missing
// bytes: a phone with 32 bits could not even hold it.
func (c *cursor) varint() int {
	if c.short || len(c.rest) == 0 {
		c.short = true
		return 0
	}
	size := 1 << (c.rest[0] >> 6)
	value := uint64(0)
	for _, digit := range c.take(size) {
		value = value<<8 | uint64(digit)
	}
	value &^= 3 << (8*size - 2)
	if value > largest {
		c.short = true
		return 0
	}
	return int(value)
}
