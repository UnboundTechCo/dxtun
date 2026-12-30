package peek

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
)

// QUIC reads the name from the first datagrams of a QUIC connection. The
// ClientHello is in its Initial packets, whose keys everybody can derive
// (RFC 9001, section 5.2). Browsers spread it over several, in any order.
type QUIC struct {
	message [Most]byte
	have    [Most / 8]byte // one bit for each byte of message that is there
	started bool
}

// version is one of QUIC with what its Initial packets need.
type version struct {
	salt    string
	label   string
	initial byte // the type of an Initial packet
}

var versions = map[uint32]version{
	1:          {salt: "38762cf7f55934b34d179ae6a4c80cadccbb7f0a", label: "quic ", initial: 0},
	0x6b3343cf: {salt: "0dede3def700a6db819381be6e269dcbf9bd2ed9", label: "quicv2 ", initial: 1}, // RFC 9369
}

const (
	quicPadding = 0
	quicPing    = 1
	quicCrypto  = 6
	sampleSize  = 16
	sealSize    = 16
)

// Add reads one more datagram of the app.
func (q *QUIC) Add(datagram []byte) (name string, state State) {
	for len(datagram) > 0 {
		frames, rest, ok := openInitial(datagram)
		if !ok {
			break
		}
		q.started = true
		q.gather(frames)
		datagram = rest
	}
	if !q.started {
		return "", None
	}
	return fromHello(q.message[:q.gathered()])
}

// gather keeps the pieces of the message that the frames of a packet hold.
func (q *QUIC) gather(frames []byte) {
	c := cursor{rest: frames}
	for !c.short && len(c.rest) > 0 {
		switch c.varint() {
		case quicPadding, quicPing:
		case quicCrypto:
			offset := c.varint()
			piece := c.take(c.varint())
			if offset < 0 || offset+len(piece) > len(q.message) {
				return
			}
			copy(q.message[offset:], piece)
			for at := offset; at < offset+len(piece); at++ {
				q.have[at/8] |= 1 << (at % 8)
			}
		default:
			return // no other frame comes before the name
		}
	}
}

// gathered is how many bytes from the start on are there.
func (q *QUIC) gathered() int {
	size := 0
	for size < len(q.message) && q.have[size/8]&(1<<(size%8)) != 0 {
		size++
	}
	return size
}

// openInitial decrypts the Initial packet at the start of datagram and gives
// what follows it.
func openInitial(datagram []byte) (frames, rest []byte, ok bool) {
	c := cursor{rest: datagram}
	first, number := c.number(1), c.number(4)
	kind, known := versions[uint32(number)]
	const longPacket = 0xc0
	if !known || first&longPacket != longPacket || byte(first>>4)&3 != kind.initial {
		return nil, nil, false
	}
	destination := c.take(c.number(1))
	c.take(c.number(1)) // source
	c.take(c.varint())  // token
	size := c.varint()
	if c.short || size > len(c.rest) || size < 4+sampleSize {
		return nil, nil, false
	}
	start := len(datagram) - len(c.rest)
	packet := append([]byte(nil), datagram[:start+size]...)
	frames, ok = kind.open(packet, start, destination)
	return frames, c.rest[size:], ok
}

// open takes the protection off (RFC 9001, sections 5.3 and 5.4). The packet
// number begins at start.
func (v version) open(packet []byte, start int, destination []byte) ([]byte, bool) {
	keys, ok := v.keys(destination)
	if !ok {
		return nil, false
	}
	var mask [aes.BlockSize]byte
	keys.header.Encrypt(mask[:], packet[start+4:start+4+sampleSize])
	packet[0] ^= mask[0] & 0x0f
	length := int(packet[0]&3) + 1
	nonce := append([]byte(nil), keys.nonce...)
	for i := range length {
		packet[start+i] ^= mask[1+i]
		nonce[len(nonce)-length+i] ^= packet[start+i]
	}
	body := packet[start+length:]
	frames, err := keys.body.Open(body[:0], nonce, body, packet[:start+length])
	return frames, err == nil
}

type keys struct {
	header cipher.Block
	body   cipher.AEAD
	nonce  []byte
}

func (v version) keys(destination []byte) (keys, bool) {
	salt, _ := hex.DecodeString(v.salt)
	secret, err := hkdf.Extract(sha256.New, destination, salt)
	if err != nil {
		return keys{}, false
	}
	client := expand(secret, "client in", sha256.Size)
	header, err := aes.NewCipher(expand(client, v.label+"hp", 16))
	if err != nil {
		return keys{}, false
	}
	block, err := aes.NewCipher(expand(client, v.label+"key", 16))
	if err != nil {
		return keys{}, false
	}
	body, err := cipher.NewGCM(block)
	return keys{header: header, body: body, nonce: expand(client, v.label+"iv", 12)}, err == nil
}

// expand is HKDF-Expand-Label without a context (RFC 8446, section 7.1).
func expand(secret []byte, label string, size int) []byte {
	label = "tls13 " + label
	info := binary.BigEndian.AppendUint16(nil, uint16(size))
	info = append(append(append(info, byte(len(label))), label...), 0)
	key, _ := hkdf.Expand(sha256.New, secret, string(info), size)
	return key
}
