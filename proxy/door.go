package proxy

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/UnboundTechCo/dxtun/clock"
)

const (
	// callers is how many connections wait at once until the proxy takes them. A
	// system keeps only so many waiting at a port: 128 on iOS and macOS, and in
	// an app on Android. Apple's systems reset one more, and Linux drops it.
	callers = 64
	// fresh is how long an app surely waits for its connection. After that it
	// may have given up, and it doesn't always say so.
	fresh = 2 * time.Second
)

// door lets only so many go to the proxy. The others wait here for their turn.
type door struct {
	access sync.Mutex
	line   []*caller // who came first is first
	// knocking are those that the system didn't let in yet, and waiting they
	// and those that the proxy didn't take yet.
	knocking, waiting int
}

// caller is somebody at the door.
type caller struct {
	came time.Time
	turn chan struct{} // closed once it comes
}

// enter waits for a turn to knock. That is over with heard, and with taken the
// proxy has one less waiting, too. Both may be called again.
func (d *door) enter(ctx context.Context) (heard, taken func(), err error) {
	c := &caller{came: time.Now(), turn: make(chan struct{})}
	d.join(c)
	select {
	case <-c.turn:
	case <-ctx.Done():
		d.giveUp(c)
		return nil, nil, ctx.Err()
	}
	heard = sync.OnceFunc(func() { d.oneLess(&d.knocking) })
	return heard, sync.OnceFunc(func() { heard(); d.oneLess(&d.waiting) }), nil
}

// join has c stand in line, if only for a moment.
func (d *door) join(c *caller) {
	d.access.Lock()
	defer d.access.Unlock()
	d.line = append(d.line, c)
	d.next()
}

func (d *door) oneLess(of *int) {
	d.access.Lock()
	defer d.access.Unlock()
	*of--
	d.next()
}

// next has the first in line knock, as long as there is room. Who isn't fresh
// any more lets the others go first, and among those the newest does. The caller
// holds the lock.
func (d *door) next() {
	for len(d.line) > 0 && d.knocking < knocks && d.waiting < callers {
		at := slices.IndexFunc(d.line, func(c *caller) bool { return clock.Age(c.came) < fresh })
		if at < 0 {
			at = len(d.line) - 1
		}
		close(d.line[at].turn)
		d.line = slices.Delete(d.line, at, at+1)
		d.knocking++
		d.waiting++
	}
}

// giveUp takes c out of the line. If its turn came just now, the next one has it.
func (d *door) giveUp(c *caller) {
	d.access.Lock()
	defer d.access.Unlock()
	if at := slices.Index(d.line, c); at >= 0 {
		d.line = slices.Delete(d.line, at, at+1)
		return
	}
	d.knocking--
	d.waiting--
	d.next()
}
