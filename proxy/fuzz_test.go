package proxy

import (
	"bytes"
	"testing"
)

// Whatever the proxy says, nothing breaks.
func FuzzReply(f *testing.F) {
	f.Add([]byte{5, 0, 0, 1, 127, 0, 0, 1, 0, 80})
	f.Add([]byte{5, 0, 0, 4, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 80})
	f.Add([]byte{5, 0, 0, 3, 1, 'a', 0, 80})
	f.Add([]byte{5, 1, 0, 1, 0, 0, 0, 0, 0, 0})
	f.Fuzz(func(t *testing.T, said []byte) {
		if _, err := readReply(bytes.NewReader(said)); err == nil && (len(said) < replyFixed+portSize || said[1] != succeeded) {
			t.Errorf("%x counted as a yes", said)
		}
	})
}

// And neither does what it puts before a datagram.
func FuzzHeader(f *testing.F) {
	f.Add([]byte{0, 0, 0, 1, 93, 184, 216, 34, 1, 187, 'h', 'e', 'l', 'l', 'o'})
	f.Add([]byte{0, 0, 0, 4, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 1, 187})
	f.Fuzz(func(t *testing.T, datagram []byte) {
		source, size, ok := parseHeader(datagram)
		if ok && (size > len(datagram) || !source.IsValid()) {
			t.Errorf("%x: a header of %d bytes, from %v", datagram, size, source)
		}
	})
}
