//go:build unix

package dxtun

import (
	"net"
	"testing"
	"time"
)

// F2, H5: on another network the UDP sockets outside the tunnel are opened
// anew. Nothing else is touched: a TCP connection whose way is gone ends by
// itself.
func TestMoved(t *testing.T) {
	prepared := make(chan string, 10)
	w := newWorld(t, func(c *Config) {
		c.Prepare = func(network string, _ uintptr) error { prepared <- network; return nil }
	})
	address := home(t)
	atHome, call, page := w.talk(t, address), w.talk(t, "192.0.2.1:7"), w.dial(t, "192.0.2.1:7")
	conns := []net.Conn{atHome, call, page}
	for _, conn := range conns {
		echo(t, conn, "hello")
	}
	through := len(w.core.Streams())
	w.Moved()
	if open := w.talks.opened.count(); open != 1 {
		t.Errorf("%d UDP sockets talk", open)
	}
	started := time.Now()
	for _, conn := range conns {
		echo(t, conn, "hello again")
	}
	if took := time.Since(started); took > time.Second {
		t.Errorf("took %v", took)
	}
	if len(prepared) != 2 {
		t.Errorf("%d sockets were opened outside", len(prepared))
	}
	if now := len(w.core.Streams()); now != through {
		t.Errorf("%d new connections through the proxy", now-through)
	}
}
