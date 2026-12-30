//go:build unix

package dxtun

import (
	"errors"
	"net/netip"
	"testing"
	"time"

	"github.com/UnboundTechCo/dxtun/split"
	"github.com/UnboundTechCo/dxtun/tunneltest"
)

// L: a ping goes out only to the network the device is on. The tunnel answers
// all others.
func TestPing(t *testing.T) {
	prepared := make(chan string, 9)
	w := newWorld(t, func(c *Config) {
		c.Split = split.Split{Mode: split.Exclude, Addresses: []split.Addresses{split.NewRanges([]netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")})}}
		c.Prepare = func(network string, _ uintptr) error { prepared <- network; return nil }
	})
	if _, err := w.phone.Ping("93.184.216.34", []byte("hello"), soon); err != nil || len(prepared) > 0 {
		t.Errorf("behind the proxy: %v, %d sockets", err, len(prepared))
	}
	answers := tunneltest.AnswersPings()
	if _, err := w.phone.Ping("127.0.0.1", []byte("hello"), 200*time.Millisecond); (err == nil) != answers || len(prepared) != 1 {
		t.Errorf("at home: %v, %d sockets", err, len(prepared))
	}
	if _, err := w.phone.Ping("192.0.2.1", []byte("hello"), 200*time.Millisecond); !errors.Is(err, tunneltest.ErrNoReply) {
		t.Errorf("where nobody is: %v", err)
	}
}
