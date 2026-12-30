package names

import (
	"sync"
	"time"
)

const (
	// firstPatience is how long a lookup waits before anything was learned.
	firstPatience = 3 * time.Second
	// leastPatience keeps a fast path from counting a lookup as stalled that
	// the resolver behind the proxy is merely slow on.
	leastPatience = 2 * time.Second
	// mostPatience is half of a lookup's time, so one that is asked again
	// still has the other half.
	mostPatience = lookupTime / 2
)

// patience learns how long the lookups through the proxy take, the way TCP
// learns its round trip time (RFC 6298), and says how long one may wait before
// it counts as stalled: well above what lookups take on this path, and at
// least twice their average.
type patience struct {
	access          sync.Mutex
	learned         bool
	average, spread time.Duration
}

// observe takes how long an answered lookup took.
func (p *patience) observe(took time.Duration) {
	p.access.Lock()
	defer p.access.Unlock()
	if !p.learned {
		p.learned, p.average, p.spread = true, took, took/2
		return
	}
	p.spread = (3*p.spread + (p.average - took).Abs()) / 4
	p.average = (7*p.average + took) / 8
}

// wait is how long a lookup may wait for its answer before it is asked again.
func (p *patience) wait() time.Duration {
	p.access.Lock()
	defer p.access.Unlock()
	if !p.learned {
		return firstPatience
	}
	return min(max(p.average+4*p.spread, 2*p.average, leastPatience), mostPatience)
}
