package relay

import (
	"slices"
	"testing"
)

// record is one with size bytes in it.
func record(kind byte, size int) []byte {
	return append([]byte{kind, 3, 3, byte(size >> 8), byte(size)}, make([]byte, size)...)
}

// However the bytes are cut, only the end of a record counts as whole.
func TestRecords(t *testing.T) {
	sent := slices.Concat(record(22, 90), record(20, 1), record(23, 0), record(23, 300))
	ends := []int{95, 101, 106, 411}
	for _, piece := range []int{1, 3, 5, 6, 95, 100, 410, 411} {
		var r records
		for at := 0; at < len(sent); at += piece {
			end := min(at+piece, len(sent))
			if whole := r.whole(sent[at:end]); whole != slices.Contains(ends, end) {
				t.Errorf("in pieces of %d, whole is %v at %d", piece, whole, end)
			}
		}
	}
}

func TestNoRecords(t *testing.T) {
	for what, sent := range map[string]string{
		"text":                "HTTP/1.1 200 OK\r\n",
		"another version":     "\x17\x02\x03\x00\x10 and more",
		"longer than allowed": "\x17\x03\x03\xff\xff and more",
		"text after a record": string(record(23, 4)) + "and more",
	} {
		var r records
		if !r.whole([]byte(sent)) || !r.whole([]byte{23, 3, 3, 0, 9}) {
			t.Errorf("%s: waits for the rest of a record", what)
		}
	}
}
