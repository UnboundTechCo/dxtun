//go:build unix

package dxtun

import (
	"sync/atomic"
	"testing"
	"time"
)

// J1: the core gives back the memory of ended connections only after a while.
// Until then no more are ended, unless it gets really tight.
func TestMemoryComesBackLate(t *testing.T) {
	for what, test := range map[string]struct {
		left int64
		open int // of nine, after two looks
	}{
		"a little short": {scarce - 1, 6},
		"nearly none":    {scarce/2 - 1, 4},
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
				echo(t, w.dial(t, "93.184.216.34:7"), "hello")
			}
			last := w.dial(t, "93.184.216.34:7")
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
