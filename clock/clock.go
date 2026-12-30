// Package clock tells how long ago something was, although a device sleeps and
// its clock gets set.
package clock

import (
	"sync/atomic"
	"time"
)

// Last is when something happened last. It goes by the time that the device was
// awake since, so setting the clock changes nothing. Any number of goroutines
// may use it.
type Last struct {
	start time.Time
	after atomic.Int64
}

// Now is a Last that happened just now.
func Now() Last { return Last{start: time.Now()} }

// Again notes that it happened once more.
func (l *Last) Again() { l.after.Store(int64(time.Since(l.start))) }

// Ago is how long ago that was.
func (l *Last) Ago() time.Duration { return time.Since(l.start) - time.Duration(l.after.Load()) }

// Age is how long ago then was, the time that the device slept included. What
// others promised to keep for a while is not kept longer because we slept.
func Age(then time.Time) time.Duration {
	now := time.Now()
	// The time that Go counts stops while a device sleeps, and the time of day
	// doesn't. Without the first, Sub goes by the second.
	return max(now.Sub(then), now.Round(0).Sub(then.Round(0)))
}
