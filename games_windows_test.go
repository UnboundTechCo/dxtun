package dxtun

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/UnboundTechCo/dxtun/tunneltest"
)

// distracted is a watcher that keeps the tunnel from the datagrams of a socket
// for a moment once the first is there, as a busy computer does.
type distracted struct{ *watched }

func (d distracted) Conversation(port uint16) (func(int), func(int)) {
	sent, received := d.watched.Conversation(port)
	var first sync.Once
	return sent, func(bytes int) {
		first.Do(func() { time.Sleep(50 * time.Millisecond) })
		received(bytes)
	}
}

// D9: a game that is streamed gets each frame whole, though all of it comes at
// once. Windows by itself would lose what is over 64 KB.
func TestAFrameOfVideo(t *testing.T) {
	w := newWorldOf(t, 9000, func(c *Config) { c.Watcher = distracted{c.Watcher.(*watched)} }, games{})
	for _, datagrams := range []int{100, 400} {
		game := w.talk(t, fmt.Sprintf("192.0.2.1:%d", portFrames))
		before := w.phone.Received.Load()
		game.Write(frame(datagrams, 1200))
		came := func() int { return int(w.phone.Received.Load() - before) }
		if !tunneltest.Within(soon, func() bool { return came() == datagrams }) {
			t.Errorf("%d of %d datagrams came", came(), datagrams)
		}
	}
}
