package dxtun

import (
	"context"
	"runtime/debug"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/UnboundTechCo/dxtun/relay"
)

// room is what new connections wait for where memory has a limit (J2). A browser
// opens hundreds in the same moment, and what they take shows a little later in
// what is left.
type room struct {
	// opening are those inside that had no answer yet. Until then they may still
	// take all that a connection does.
	inside, opening atomic.Int64
	// coming is how many of those that were ended nobody has come for yet.
	coming atomic.Int64

	access  sync.Mutex
	line    []*place  // those that wait, the first one first
	looking bool      // whether somebody looks again soon
	given   time.Time // when memory was given back last
}

// place is what one connection has of the room.
type place struct {
	room    *room // nil without a limit
	came    time.Time
	waited  bool          // whether there was no room at first
	free    chan struct{} // closed once it is let in
	opening atomic.Bool
}

// enter waits until there is memory for one more connection. First come, first
// served.
func (m *memory) enter(ctx context.Context) (*place, error) {
	if m == nil {
		return &place{}, nil
	}
	p := &place{room: &m.room, came: time.Now(), free: make(chan struct{})}
	p.opening.Store(true)
	m.join(p)
	select {
	case <-p.free:
		return p, nil
	case <-ctx.Done():
		m.giveUp(p)
		return nil, ctx.Err()
	}
}

// join has p stand in line.
func (m *memory) join(p *place) {
	m.access.Lock()
	defer m.access.Unlock()
	m.line = append(m.line, p)
	m.letIn()
	p.waited = len(m.line) > 0
}

// giveUp takes p out of the line, or out of the room if it was let in just now.
func (m *memory) giveUp(p *place) {
	m.access.Lock()
	defer m.access.Unlock()
	if at := slices.Index(m.line, p); at >= 0 {
		m.line = slices.Delete(m.line, at, at+1)
	} else {
		p.leave()
	}
}

// letIn lets in as many as there is room for, and looks again soon if some still
// wait. The caller holds the lock.
func (m *memory) letIn() {
	for len(m.line) > 0 && m.hasRoom() {
		close(m.line[0].free)
		m.line = slices.Delete(m.line, 0, 1)
		m.coming.Add(-1)
		m.inside.Add(1)
		m.opening.Add(1)
	}
	if len(m.line) == 0 || m.looking {
		return
	}
	m.looking = true
	m.tunnel.tasks.After(lookAgain, func() {
		m.access.Lock()
		defer m.access.Unlock()
		m.looking = false
		m.letIn()
	})
}

// hasRoom tells whether there is memory for one more. When it gets short, what
// nobody uses is given back, and others end. A few always get in: with so few it
// isn't the connections that take the memory.
func (m *memory) hasRoom() bool {
	if m.inside.Load() < few {
		return true
	}
	still := (m.opening.Load() + 1) * forOne
	left := m.tunnel.config.Left() - still
	if left < plenty && m.giveBack(left < least) {
		left = m.tunnel.config.Left() - still
	}
	if left < plenty {
		m.makeRoom()
	}
	return left >= least
}

// giveBack gives the system what nobody uses. That takes some milliseconds, so it
// isn't done all the time, but sooner again when somebody has to wait.
func (m *memory) giveBack(waits bool) bool {
	rest := restAfter
	if waits {
		rest = lookEach
	}
	if time.Since(m.given) < rest {
		return false
	}
	m.given = time.Now()
	debug.FreeOSMemory()
	return true
}

// makeRoom ends a quarter of the connections, or more if more wait, of those that
// nobody needs. The longer the first in line waits, the less patience there is
// with others that wait for an answer, down to half. None end while those that
// ended last make room, for as many as they were or for as long as the core may
// take.
func (m *memory) makeRoom() {
	if m.coming.Load() <= 0 || m.sinceEnded() >= letGo/2 {
		grace := max(patience/2, patience-time.Since(m.line[0].came))
		m.endQuarter(len(m.line), finished, grace)
	}
}

// answered notes that something came from the other side: what is left shows by
// now what the connection takes.
func (p *place) answered() {
	if p.opening.Load() && p.opening.Swap(false) {
		p.room.opening.Add(-1)
	}
}

// watch gives a count that notes the answer as well.
func (p *place) watch(received relay.Count) relay.Count {
	return func(bytes int) {
		p.answered()
		received(bytes)
	}
}

// leave gives the place back, once.
func (p *place) leave() {
	if p.room != nil {
		p.answered()
		p.room.inside.Add(-1)
	}
}
