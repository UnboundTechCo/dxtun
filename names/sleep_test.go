package names

import (
	"testing"
	"testing/synctest"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

// A device sleeps, and no timer runs meanwhile. The connection from before is
// one that networks have dropped by then, and the answers are old.
func TestAfterASleep(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var slept time.Duration
		s := &server{}
		names, stop := begin(t, s, func(o *Options) {
			o.age = func(then time.Time) time.Duration { return time.Since(then) + slept }
		})
		defer stop()
		for _, step := range []struct {
			slept         time.Duration
			asked, dialed int
		}{{0, 1, 1}, {0, 1, 1}, {time.Hour, 2, 2}, {0, 2, 2}} {
			slept = step.slept
			if answer := look(t, names, "a.example.", dnsmessage.TypeA); len(answer.Answers) != 1 {
				t.Errorf("after %v: %v", slept, answer.RCode)
			}
			if len(s.names) != step.asked || s.dialed != step.dialed {
				t.Errorf("after %v: asked %d times on %d connections", slept, len(s.names), s.dialed)
			}
		}
	})
}
