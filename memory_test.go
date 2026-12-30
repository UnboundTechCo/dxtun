//go:build unix

package dxtun

import (
	"math"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/UnboundTechCo/dxtun/tunneltest"
)

// J1: when memory runs short, connections end that nobody needs, those that were
// idle longest first and no more than needed.
func TestMemoryRunsShort(t *testing.T) {
	const enough = 6
	var short atomic.Bool
	var w *world
	w = newWorld(t, func(c *Config) {
		c.Small = true
		c.Left = func() int64 {
			if short.Load() && w.flows.count()+w.talks.opened.count() > enough {
				return scarce - 1
			}
			return math.MaxInt64
		}
	})
	var conns []net.Conn
	for i := range 8 {
		if i%2 == 0 {
			conns = append(conns, w.dial(t, "93.184.216.34:7"))
		} else {
			conns = append(conns, w.talk(t, "93.184.216.34:7"))
		}
		echo(t, conns[i], "hello")
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(finished)
	short.Store(true)
	echo(t, conns[7], "a packet, so that somebody looks")
	if !tunneltest.Within(soon, func() bool { return strings.Contains(w.watched.log(), "ended 2 of 8") }) {
		t.Fatalf("the log says %q", w.watched.log())
	}
	if _, err := conns[0].Read(make([]byte, 1)); err == nil {
		t.Error("the longest idle connection is still open")
	}
	for _, conn := range conns[2:] {
		echo(t, conn, "still here")
	}
	if tcp, udp := w.flows.count(), w.talks.opened.count(); tcp != 3 || udp != 3 {
		t.Errorf("%d connections and %d UDP sockets are open", tcp, udp)
	}
}

// J1: giving back what nobody uses is tried first, and without packets nobody
// looks at the memory.
func TestMemoryIsGivenBack(t *testing.T) {
	var asked atomic.Int64
	w := newWorld(t, func(c *Config) {
		c.Left = func() int64 {
			if asked.Add(1) == 1 {
				return 0
			}
			return math.MaxInt64
		}
	})
	conn := w.dial(t, "93.184.216.34:7")
	echo(t, conn, "hello")
	if !tunneltest.Within(soon, func() bool { return asked.Load() >= 2 }) {
		t.Fatal("nobody looked again")
	}
	time.Sleep(restAfter)
	before := asked.Load()
	time.Sleep(3 * lookEach)
	if now := asked.Load(); now != before {
		t.Errorf("an idle phone was looked at %d times", now-before)
	}
	echo(t, conn, "still here")
	if log := w.watched.log(); log != "" {
		t.Errorf("the log says %q", log)
	}
}
