//go:build unix

package dxtun

import (
	"context"
	"errors"
	"io"
	"runtime/debug"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/UnboundTechCo/dxtun/tunneltest"
)

// full is a world without memory for a connection, but for a few.
func full(t *testing.T, behind ...tunneltest.Internet) *world {
	return newWorld(t, func(c *Config) {
		c.Small, c.Left = true, func() int64 { return least }
	}, behind...)
}

const someone = "93.184.216.34:7"

// getsIn tells how long one more connection takes, and why it failed.
func (w *world) getsIn(t *testing.T, within time.Duration) (time.Duration, error) {
	began := time.Now()
	ctx, cancel := context.WithTimeout(t.Context(), within)
	defer cancel()
	conn, err := w.phone.Dial(ctx, someone)
	if err == nil {
		conn.Close()
	}
	return time.Since(began), err
}

// J2: when others take the memory, a few connections still get in at once, and
// one more as soon as nobody needs one of them any more. A reset ends those that
// wait.
func TestAFewAlwaysGetIn(t *testing.T) {
	w := full(t)
	fill := func() {
		began := time.Now()
		for range few {
			echo(t, w.dial(t, someone), "hello")
		}
		if took := time.Since(began); took > finished/2 {
			t.Errorf("the first %d took %v", few, took)
		}
	}
	fill()
	time.AfterFunc(away, w.Reset)
	if took, err := w.getsIn(t, soon); err == nil || took < away || took > finished/2 {
		t.Errorf("one that waited for a reset had %v after %v", err, took)
	}
	fill()
	// They are idle for as long as it waits, and that makes it shorter.
	if took, err := w.getsIn(t, soon); err != nil || took < finished/2-away || took > finished {
		t.Errorf("one more had %v after %v", err, took)
	}
}

// J2: first come, first served.
func TestFirstComeFirstServed(t *testing.T) {
	w := full(t)
	inside := make([]io.Closer, few)
	for i := range inside {
		inside[i] = w.dial(t, someone)
	}
	got := make(chan string)
	for _, who := range []string{"the first", "the second"} {
		go func() {
			if conn, err := w.phone.Dial(t.Context(), someone); err == nil {
				got <- who
				<-t.Context().Done()
				conn.Close()
			}
		}()
		time.Sleep(100 * time.Millisecond)
	}
	for i, want := range []string{"the first", "the second"} {
		inside[i].Close()
		select {
		case who := <-got:
			if who != want {
				t.Errorf("%s got in, not %s", who, want)
			}
		case <-time.After(finished):
			t.Errorf("%s didn't get in", want)
		}
	}
}

// J2: an app that gave up while it waited takes no place from others.
func TestOneThatGaveUpTakesNoPlace(t *testing.T) {
	w := full(t)
	inside := w.dial(t, someone)
	for range few - 1 {
		w.dial(t, someone)
	}
	w.core.GoWrong(tunneltest.Silent)
	if _, err := w.getsIn(t, away); err == nil {
		t.Fatal("there was room")
	}
	inside.Close()
	if !tunneltest.Within(finished, func() bool { return w.memory.places() == [3]int{0, few - 1, few - 1} }) {
		t.Errorf("%v wait, are inside and are opening", w.memory.places())
	}
	w.core.GoWrong(tunneltest.NoFault)
	if took, err := w.getsIn(t, soon); err != nil || took > finished/2 {
		t.Errorf("the next one had %v after %v", err, took)
	}
}

// A3, H3: a bug in what tells the memory ends the tunnel as soon as any other,
// although some wait for memory.
func TestABugWhileOthersWait(t *testing.T) {
	var bug atomic.Bool
	w := newWorld(t, func(c *Config) {
		c.Small, c.Left = true, func() int64 {
			if bug.Load() && strings.Contains(string(debug.Stack()), ").enter(") {
				panic("a bug")
			}
			return least
		}
		c.Crashed = func(any, []byte) {}
	})
	for range few {
		w.dial(t, someone)
	}
	go w.phone.Dial(t.Context(), someone)
	if !tunneltest.Within(soon, func() bool { return w.memory.places()[0] == 1 }) {
		t.Fatal("nobody waits")
	}
	bug.Store(true)
	go w.phone.Dial(t.Context(), someone)
	select {
	case <-w.Done():
	case <-time.After(closeWithin / 2):
		t.Error("the tunnel is still there")
		<-w.Done()
	}
	if !errors.Is(w.Err(), ErrBug) {
		t.Errorf("ended with %v", w.Err())
	}
}
