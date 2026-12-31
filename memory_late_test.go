//go:build unix

package dxtun

import (
	"io"
	"sync/atomic"
	"testing"
	"time"
)

// J1: the core gives back the memory of ended connections only after a while.
// Until then no more are ended, unless it gets really tight. Only then such end
// too whose apps wait for an answer.
func TestMemoryComesBackLate(t *testing.T) {
	const answers, silence = "93.184.216.34:7", "93.184.216.34:9"
	for what, test := range map[string]struct {
		left int64
		to   string
		open int // of nine, after two looks
	}{
		"a little short":           {scarce - 1, answers, 6},
		"nearly none":              {scarce/2 - 1, answers, 4},
		"a little short, all wait": {scarce - 1, silence, 9},
		"nearly none, all wait":    {scarce/2 - 1, silence, 4},
	} {
		t.Run(what, func(t *testing.T) {
			var short atomic.Bool
			w := newWorld(t, func(c *Config) {
				c.Small = true
				c.Left = func() int64 {
					if short.Load() {
						return test.left
					}
					return 2 * scarce
				}
			})
			for range 8 {
				conn := w.dial(t, test.to)
				io.WriteString(conn, "hello")
				if test.to == answers {
					conn.Read(make([]byte, 9))
				}
			}
			last := w.dial(t, answers)
			if test.to == answers {
				time.Sleep(finished)
			}
			short.Store(true)
			for start := time.Now(); time.Since(start) < restAfter+3*lookEach; time.Sleep(lookEach / 5) {
				echo(t, last, "a packet, so that somebody looks")
			}
			if open := w.flows.count(); open != test.open {
				t.Errorf("%d connections are open, want %d\n%s", open, test.open, w.watched.log())
			}
		})
	}
}
