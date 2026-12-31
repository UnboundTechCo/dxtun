package names

import (
	"fmt"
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

// E6: a resolver closes a connection that asks nothing for 10 seconds, and the
// proxy may pass that on late. No lookup waits on a connection like that.
func TestNoLookupWaitsOnARestedConnection(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		last := map[int]time.Time{}
		s := &server{answer: func(conn int, name string) *dnsmessage.Message {
			before, again := last[conn]
			last[conn] = time.Now()
			if again && time.Since(before) >= 10*time.Second {
				return nil
			}
			return addressed(conn, name)
		}}
		names, stop := begin(t, s, nil)
		defer stop()
		for _, seconds := range []int{0, 5, 7, 9, 10, 11, 12, 25} {
			time.Sleep(time.Duration(seconds) * time.Second)
			started := time.Now()
			answer := look(t, names, fmt.Sprintf("after%d.example.", seconds), dnsmessage.TypeA)
			if len(answer.Answers) != 1 || time.Since(started) > 0 {
				t.Errorf("after %d seconds: %v after %v", seconds, answer.RCode, time.Since(started))
			}
		}
	})
}
