package peek

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"math"
	"math/rand/v2"
	"testing"

	"github.com/UnboundTechCo/dxtun/tunneltest"
)

// The keys of RFC 9001, appendix A.1.
func TestInitialKeys(t *testing.T) {
	keys, ok := versions[1].keys([]byte{0x83, 0x94, 0xc8, 0xf0, 0x3e, 0x51, 0x57, 0x08})
	if !ok || hex.EncodeToString(keys.nonce) != "fa044b2f42a3fd3b46fb255c" {
		t.Errorf("nonce %x", keys.nonce)
	}
	secret := []byte{0x7d, 0xb5, 0xdf, 0x06, 0xe7, 0xa6, 0x9e, 0x43, 0x24, 0x96, 0xad, 0xed, 0xb0, 0x08, 0x51, 0x92, 0x35, 0x95, 0x22, 0x15, 0x96, 0xae, 0x2a, 0xe9, 0xfb, 0x81, 0x15, 0xc1, 0xe9, 0xed, 0x0a, 0x44}
	client := expand(secret, "client in", 32)
	if hex.EncodeToString(client) != "c00cf151ca5be075ed0ebfb5c80323c42d6b7db67881289af4008f1f6c357aea" {
		t.Errorf("client secret %x", client)
	}
	if key := expand(client, "quic key", 16); hex.EncodeToString(key) != "1f369613dd76d5467730efcbe3b1a22d" {
		t.Errorf("key %x", key)
	}
}

type piece struct{ from, to int }

// initial makes the Initial packet that holds the given pieces of message.
func initial(t testing.TB, number uint32, message []byte, pieces []piece) []byte {
	t.Helper()
	kind := versions[number]
	destination := []byte{1, 2, 3, 4, 5, 6, 7, 8}
	keys, _ := kind.keys(destination)
	var frames []byte
	for _, piece := range pieces {
		frames = append(frames, quicPing, quicPadding, quicCrypto)
		frames = binary.BigEndian.AppendUint16(frames, uint16(piece.from)|0x4000)
		frames = binary.BigEndian.AppendUint16(frames, uint16(piece.to-piece.from)|0x4000)
		frames = append(frames, message[piece.from:piece.to]...)
	}
	frames = append(frames, make([]byte, max(0, 1100-len(frames)))...)

	header := []byte{0xc1 | kind.initial<<4} // a packet number of 2 bytes
	header = binary.BigEndian.AppendUint32(header, number)
	header = append(append(header, byte(len(destination))), destination...)
	header = append(header, 0, 0) // no source, no token
	header = binary.BigEndian.AppendUint16(header, uint16(2+len(frames)+sealSize)|0x4000)
	start := len(header)
	header = append(header, 0, 9)
	nonce := bytes.Clone(keys.nonce)
	nonce[11] ^= 9
	packet := keys.body.Seal(bytes.Clone(header), nonce, frames, header)
	var mask [16]byte
	keys.header.Encrypt(mask[:], packet[start+4:start+4+sampleSize])
	packet[0] ^= mask[0] & 0x0f
	packet[start] ^= mask[1]
	packet[start+1] ^= mask[2]
	return packet
}

// G4: QUIC, in one datagram or several, in order or not, version 1 or 2.
func TestQUIC(t *testing.T) {
	message := hello(t, "site.example")[recordHeaderSize:]
	size := len(message)
	for number := range versions {
		whole := new(QUIC)
		if name, state := whole.Add(initial(t, number, message, []piece{{0, size}})); name != "site.example" || state != Found {
			t.Errorf("version %x: %q, %d", number, name, state)
		}
		// Ten pieces, shuffled, two in each of five datagrams.
		var pieces []piece
		for i := range 10 {
			pieces = append(pieces, piece{size * i / 10, size * (i + 1) / 10})
		}
		rand.Shuffle(len(pieces), func(i, j int) { pieces[i], pieces[j] = pieces[j], pieces[i] })
		spread := new(QUIC)
		state, name := NotYet, ""
		for at := 0; at < len(pieces); at += 2 {
			if state == None {
				t.Fatalf("version %x: given up", number)
			}
			name, state = spread.Add(initial(t, number, message, pieces[at:at+2]))
		}
		if name != "site.example" || state != Found {
			t.Errorf("version %x in pieces: %q, %d", number, name, state)
		}
	}
	both := append(initial(t, 1, message, []piece{{100, size}}), initial(t, 1, message, []piece{{0, 100}})...)
	if name, _ := new(QUIC).Add(both); name != "site.example" {
		t.Errorf("two packets in one datagram: %q", name)
	}
}

func TestOtherDatagrams(t *testing.T) {
	broken := initial(t, 1, hello(t, "site.example")[recordHeaderSize:], []piece{{0, 100}})
	broken[len(broken)-1] ^= 1
	for what, datagram := range map[string][]byte{
		"nothing": nil, "a game": []byte("\x01\x02\x03\x04"), "changed on the way": broken,
		"another version": {0xc0, 0xfa, 0xce, 0xb0, 0x02, 0, 0, 0, 0},
	} {
		if name, state := new(QUIC).Add(datagram); state != None {
			t.Errorf("%s: %q, %d", what, name, state)
		}
	}
}

// The numbers of RFC 9000, appendix A.1. The large ones are nothing that a
// datagram can mean, also where an int has 32 bits.
func TestNumbers(t *testing.T) {
	for text, want := range map[string]struct {
		value int
		short bool
	}{
		"25": {37, false}, "4025": {37, false}, "7bbd": {15293, false}, "80010000": {largest, false},
		"c000000000000025": {37, false},
		"80010001":         {0, true}, "9d7f3e7d": {0, true}, "c2197c5eff14e88c": {0, true},
		"c000000100000000": {0, true}, "40": {0, true}, "": {0, true},
	} {
		written, _ := hex.DecodeString(text)
		c := cursor{rest: written}
		if value := c.varint(); value != want.value || c.short != want.short {
			t.Errorf("%q: %d, short %t", text, value, c.short)
		}
	}
}

// A3: a piece that says it belongs far beyond the message is passed over. The
// place is chosen so that place and size together are too much for 32 bits.
func TestAPieceFarOut(t *testing.T) {
	for _, place := range []uint64{Most - 1, Most, largest, math.MaxInt32, math.MaxUint32 + 1, 1<<62 - 1} {
		frames := binary.BigEndian.AppendUint64([]byte{quicCrypto}, place|3<<62)
		q := new(QUIC)
		q.gather(append(frames, 2, clientHello, 0))
		if q.gathered() != 0 {
			t.Errorf("a piece for %d became the start", place)
		}
	}
}

func FuzzQUIC(f *testing.F) {
	message := hello(f, "site.example")[recordHeaderSize:]
	f.Add(initial(f, 1, message, []piece{{0, len(message)}}))
	f.Fuzz(func(t *testing.T, datagram []byte) {
		new(QUIC).Add(datagram)
		// The frames too, which random input can't get at through the seal.
		q := &QUIC{started: true}
		q.gather(datagram)
		fromHello(q.message[:q.gathered()])
	})
}

// What another implementation sends is read too.
func TestARealClient(t *testing.T) {
	q := new(QUIC)
	name, state := "", NotYet
	for _, datagram := range tunneltest.QUICHello(t, "site.example") {
		if name, state = q.Add(datagram); state != NotYet {
			break
		}
	}
	if name != "site.example" || state != Found {
		t.Errorf("%q, %d", name, state)
	}
}
