//go:build unix

package dxtun

import (
	"context"
	"io"
	"net"
	"net/netip"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/UnboundTechCo/dxtun/tunneltest"
)

// J2: a download takes what others give back, up to 3 MB. One more connection
// still gets in soon: enough end that nobody needs, and those in use stay.
func TestEnoughMakeRoom(t *testing.T) {
	const all, open = 30 << 20, 100
	var download atomic.Bool
	w := limited(t, func(taken int64) int64 {
		if download.Load() {
			return least + forOne/2 + max(0, (open*forEach-taken)-3<<20)
		}
		return all - taken
	})
	used := w.dial(t, "93.184.216.34:7")
	inParallel(open-1, 20, func(int) { echo(t, w.dial(t, "93.184.216.34:7"), "hello") })
	for began := time.Now(); time.Since(began) < finished+away; time.Sleep(away) {
		echo(t, used, "still here")
	}
	download.Store(true)
	began := time.Now()
	echo(t, w.dial(t, "93.184.216.34:7"), "one more")
	if took := time.Since(began); took > time.Second {
		t.Errorf("one more got in after %v", took)
	}
	echo(t, used, "still here")
	time.Sleep(away)
	if still := w.flows.count(); still < open*7/10 {
		t.Errorf("only %d of %d are left", still, open)
	}
}

// J1, J2: when memory runs short a quarter ends. Those that wait then get what
// that gives back, and only if it isn't enough more end, as many as wait.
func TestAsManyEndAsWait(t *testing.T) {
	var short atomic.Bool
	w := newWorld(t, func(c *Config) {
		c.Small, c.Left = true, func() int64 {
			if short.Load() {
				return least
			}
			return 2 * plenty
		}
	})
	inParallel(4*few, 20, func(int) { echo(t, w.dial(t, someone), "hello") })
	last := w.dial(t, someone)
	time.Sleep(finished)
	short.Store(true)
	echo(t, last, "a packet, so that somebody looks")
	for _, want := range []string{"ended 17 of 65", "ended 40 of 48"} {
		if !tunneltest.Within(soon, func() bool { return strings.Contains(w.watched.log(), want) }) {
			t.Fatalf("the log says %q, not %q", w.watched.log(), want)
		}
		for range 40 {
			go w.phone.Dial(t.Context(), someone)
		}
	}
}

// J2: what nobody uses is given back first, and if that is enough, nobody ends.
func TestWhatNobodyUsesComesFirst(t *testing.T) {
	gaveBack := func() uint32 {
		var stats runtime.MemStats
		runtime.ReadMemStats(&stats)
		return stats.NumForcedGC
	}
	var short atomic.Bool
	var before atomic.Uint32
	w := newWorld(t, func(c *Config) {
		c.Small, c.Left = true, func() int64 {
			if short.Load() && gaveBack() == before.Load() {
				return scarce
			}
			return 2 * plenty
		}
	})
	for range few {
		echo(t, w.dial(t, someone), "hello")
	}
	time.Sleep(finished)
	before.Store(gaveBack())
	short.Store(true)
	echo(t, w.dial(t, someone), "one more")
	if open := w.flows.count(); open != few+1 {
		t.Errorf("%d are open, not %d\n%s", open, few+1, w.watched.log())
	}
}

// half is an internet that sends only the beginning of an answer on portHalf.
type half struct{ tunneltest.Everywhere }

const portHalf = 8

func (h half) Stream(address netip.AddrPort) func(context.Context, net.Conn) {
	if address.Port() != portHalf {
		return h.Everywhere.Stream(address)
	}
	return func(_ context.Context, conn net.Conn) {
		conn.Write([]byte{23, 3, 3, 1, 0, 'a', ' ', 'r', 'e', 'c', 'o', 'r', 'd'})
		io.Copy(io.Discard, conn)
	}
}

// J2: those whose app waits make room as well, when the proxy is silent. But on a
// slow network an answer takes a while, so they have longer.
func TestOnesThatWaitMakeRoom(t *testing.T) {
	w := full(t)
	w.core.Internet = half{}
	for what, begin := range map[string]func(){
		"TCP that isn't open": func() { w.core.GoWrong(tunneltest.Silent); go w.phone.Dial(t.Context(), someone) },
		"UDP":                 func() { w.core.GoWrong(tunneltest.Silent); io.WriteString(w.talk(t, someone), "hello") },
		"half an answer":      func() { w.dial(t, "93.184.216.34:8").Read(make([]byte, 20)) },
	} {
		began := time.Now()
		for range few {
			begin()
		}
		if !tunneltest.Within(soon, func() bool { return w.memory.places()[1] == few && w.core.Connections() == few }) {
			t.Fatalf("%s: %v wait, are inside and are opening", what, w.memory.places())
		}
		time.Sleep(away) // until the proxy has heard them all
		w.core.GoWrong(tunneltest.NoFault)
		_, err := w.getsIn(t, finished+patience)
		took, least := time.Since(began), finished+patience-hurry
		if err != nil || took < least || took > least+finished/3 {
			t.Errorf("%s: one more had %v after %v", what, err, took)
		}
		w.Reset()
		if !tunneltest.Within(soon, func() bool { return w.memory.places() == [3]int{} }) {
			t.Fatalf("%s: %v wait, are inside and are opening after a reset", what, w.memory.places())
		}
	}
}

// J2: one that waits for memory itself has none to give, so it doesn't end for
// others.
func TestOneInLineStays(t *testing.T) {
	w := full(t)
	inside := make([]net.Conn, few)
	for i := range inside {
		inside[i] = w.dial(t, someone)
	}
	waiting := w.talk(t, someone)
	io.WriteString(waiting, "hello")
	for began := time.Now(); time.Since(began) < finished+patience/2; time.Sleep(away) {
		for _, conn := range inside {
			echo(t, conn, "in use")
		}
	}
	inside[0].Close()
	waiting.SetReadDeadline(time.Now().Add(finished))
	if _, err := waiting.Read(make([]byte, 100)); err != nil {
		t.Errorf("it had no answer: %v\n%s", err, w.watched.log())
	}
}

// J2: others end so that one more gets in, and nobody waits until that is
// written into a slow log.
func TestNobodyWaitsForTheLog(t *testing.T) {
	over := make(chan struct{})
	defer close(over)
	w := newWorld(t, func(c *Config) {
		c.Small, c.Left = true, func() int64 { return plenty }
		log := c.Log
		c.Log = func(message string) { log(message); <-over }
	})
	for range few {
		echo(t, w.dial(t, someone), "hello")
	}
	time.Sleep(finished)
	for range 2 {
		if took, err := w.getsIn(t, soon); err != nil || took > finished/2 {
			t.Errorf("one more had %v after %v", err, took)
		}
	}
	if log := w.watched.log(); !strings.Contains(log, "memory ran short") {
		t.Errorf("nothing was logged but %q", log)
	}
}
