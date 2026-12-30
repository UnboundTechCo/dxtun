package names

import (
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

// E6: lookups share one connection, which closes once nobody asks.
func TestOneConnectionForAll(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &server{}
		names, stop := begin(t, s, nil)
		defer stop()
		var wait sync.WaitGroup
		for _, name := range []string{"a.example.", "b.example.", "c.example.", "d.example."} {
			wait.Go(func() { look(t, names, name, dnsmessage.TypeA) })
		}
		wait.Wait()
		if s.dialed != 1 {
			t.Errorf("%d connections", s.dialed)
		}
		time.Sleep(lineIdle + time.Second)
		look(t, names, "e.example.", dnsmessage.TypeA)
		if s.dialed != 2 {
			t.Errorf("%d connections after a silence", s.dialed)
		}
	})
}

// E6, E7: a shared connection that fell silent costs the first lookup its
// patience, and the next ones nothing.
func TestAStalledConnectionIsReplaced(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		silent := 0
		s := &server{answer: func(conn int, name string) *dnsmessage.Message {
			if conn == silent {
				return nil
			}
			return addressed(conn, name)
		}}
		names, stop := begin(t, s, nil)
		defer stop()
		look(t, names, "a.example.", dnsmessage.TypeA)
		silent = 1
		for _, step := range []struct {
			name   string
			within time.Duration
		}{{"b.example.", 4 * time.Second}, {"c.example.", time.Second}, {"d.example.", time.Second}} {
			started := time.Now()
			if answer := look(t, names, step.name, dnsmessage.TypeA); len(answer.Answers) != 1 || time.Since(started) > step.within {
				t.Errorf("%s: %v after %v", step.name, answer.RCode, time.Since(started))
			}
		}
		if s.dialed != 2 || len(s.warned) != 1 {
			t.Errorf("%d connections, warned %v", s.dialed, s.warned)
		}
	})
}

// Those who wait on the stalled connection move over with the first one.
func TestAllWhoWaitMoveOver(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &server{answer: func(conn int, name string) *dnsmessage.Message {
			if conn == 1 {
				return nil
			}
			return addressed(conn, name)
		}}
		names, stop := begin(t, s, nil)
		defer stop()
		started := time.Now()
		var wait sync.WaitGroup
		for _, name := range []string{"a.example.", "b.example.", "c.example."} {
			wait.Go(func() {
				if answer := look(t, names, name, dnsmessage.TypeA); len(answer.Answers) != 1 {
					t.Errorf("%s: %v", name, answer.RCode)
				}
			})
		}
		wait.Wait()
		if took := time.Since(started); took > 4*time.Second || s.dialed != 2 {
			t.Errorf("took %v on %d connections", took, s.dialed)
		}
	})
}

// A path that is just slow keeps its connection.
func TestASlowPathIsNotStalled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &server{answer: func(conn int, name string) *dnsmessage.Message {
			time.Sleep(1500 * time.Millisecond)
			return addressed(conn, name)
		}}
		names, stop := begin(t, s, nil)
		defer stop()
		for _, name := range []string{"a.example.", "b.example.", "c.example.", "d.example."} {
			look(t, names, name, dnsmessage.TypeA)
		}
		if s.dialed != 1 || len(s.warned) > 0 {
			t.Errorf("%d connections, warned %v", s.dialed, s.warned)
		}
	})
}

// E4, D5: a proxy that refuses fails the lookup at once, a silent one after
// the time of a lookup, and both count as asked (I2).
func TestALookupThatFails(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &server{refuses: true, answer: func(int, string) *dnsmessage.Message { return nil }}
		names, stop := begin(t, s, nil)
		defer stop()
		started := time.Now()
		if answer := look(t, names, "a.example.", dnsmessage.TypeA); answer.RCode != dnsmessage.RCodeServerFailure || time.Since(started) > 0 {
			t.Errorf("refused: %v after %v", answer.RCode, time.Since(started))
		}
		s.refuses = false
		if answer := look(t, names, "a.example.", dnsmessage.TypeA); answer.RCode != dnsmessage.RCodeServerFailure || time.Since(started) != lookupTime {
			t.Errorf("silent: %v after %v", answer.RCode, time.Since(started))
		}
		if equal(t, "counted", s.counted, []bool{false, false}); s.failed != 2 { // I3
			t.Errorf("told of %d failures", s.failed)
		}
	})
}

// H2: a reset ends the connection, and a lookup under way is asked once more
// on a new one.
func TestResetDuringALookup(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &server{answer: func(conn int, name string) *dnsmessage.Message {
			if conn == 1 {
				return nil
			}
			return addressed(conn, name)
		}}
		names, stop := begin(t, s, nil)
		defer stop()
		time.AfterFunc(time.Second, names.Reset)
		started := time.Now()
		if answer := look(t, names, "a.example.", dnsmessage.TypeA); len(answer.Answers) != 1 || time.Since(started) != time.Second {
			t.Errorf("%v after %v", answer.RCode, time.Since(started))
		}
		if s.dialed != 2 || len(s.warned) > 0 {
			t.Errorf("%d connections, warned %v", s.dialed, s.warned)
		}
	})
}

// What we give up ourselves is not counted (I2), and Close leaves nothing
// waiting.
func TestCloseDuringALookup(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &server{answer: func(int, string) *dnsmessage.Message { return nil }}
		names, stop := begin(t, s, nil)
		time.AfterFunc(time.Second, names.Close)
		started := time.Now()
		if answer := look(t, names, "a.example.", dnsmessage.TypeA); answer.RCode != dnsmessage.RCodeServerFailure || time.Since(started) != time.Second {
			t.Errorf("%v after %v", answer.RCode, time.Since(started))
		}
		stop()
		if equal(t, "counted", s.counted, nil); s.failed > 0 {
			t.Error("told of a failure")
		}
	})
}

func TestPatience(t *testing.T) {
	var p patience
	if p.wait() != firstPatience {
		t.Errorf("before anything was learned: %v", p.wait())
	}
	for range 20 {
		p.observe(50 * time.Millisecond)
	}
	if p.wait() != leastPatience {
		t.Errorf("on a fast path: %v", p.wait())
	}
	for range 50 {
		p.observe(1400 * time.Millisecond)
	}
	if wait := p.wait(); wait < 2700*time.Millisecond || wait > 3500*time.Millisecond {
		t.Errorf("on a slow path: %v", wait)
	}
	for range 50 {
		p.observe(9 * time.Second)
	}
	if p.wait() != mostPatience {
		t.Errorf("on a very slow path: %v", p.wait())
	}
}
