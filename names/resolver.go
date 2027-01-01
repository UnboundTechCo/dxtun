package names

import (
	"context"
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/UnboundTechCo/dxtun/task"
)

// lookupTime is how long a lookup may take altogether.
const lookupTime = 10 * time.Second

// resolver asks the resolver behind the proxy. All lookups share one
// connection. A long-lived one is what networks throttle or silently drop, so
// a lookup that waited longer than lookups take there is asked again on a new
// connection. When that one answers first, it takes the place of the old one.
type resolver struct {
	tasks *task.Group
	dial  func(ctx context.Context) (net.Conn, error)
	warn  func(message string)
	age   func(then time.Time) time.Duration

	patience patience
	// turn is taken by the lookup that asks on a new connection. One at a
	// time: on a path that is just slow, it costs one connection more at most.
	// It is given back once the lookup is answered there or waited as long
	// again, as a name that no connection answers says nothing of the shared
	// one. A lookup that stalled meanwhile takes it next (E6).
	turn chan struct{}

	access sync.Mutex
	now    *era
}

var (
	errGaveUp   = errors.New("the tunnel gave the lookup up")
	errNotAName = errors.New("not a name")
)

type outcome struct {
	answer *answer
	err    error
	took   time.Duration
	// line is the new connection that a lookup was asked again on, and in
	// is the era it was opened in.
	line *line
	in   *era
}

// ask asks q on the shared connection, there once more if that fails, and
// once on a new connection when it has waited too long there and the turn is
// free. The first answer wins (E6).
func (r *resolver) ask(ctx context.Context, q query) (*answer, error) {
	ctx, cancel := context.WithTimeout(ctx, lookupTime)
	defer cancel()
	shared, fresh := make(chan outcome, 2), make(chan outcome, 1)
	wait := r.patience.wait()
	stalled := time.NewTimer(wait)
	defer stalled.Stop()
	// giveBack gives the turn back once this lookup took it, after it settled
	// its answer, so the others see that their shared connection ended.
	giveBack := func() {}
	defer func() { giveBack() }()
	// on is the shared connection this lookup waits on, once it is known.
	var on atomic.Pointer[line]

	askShared := func() bool {
		on.Store(nil)
		return r.tasks.Go(func() { shared <- r.onShared(ctx, q, &on) })
	}
	if !askShared() {
		return nil, errGaveUp
	}
	onShared, onFresh, again, tookTurn := true, false, false, false
	// turn is the resolver's while this lookup waits to take it.
	var turn chan<- struct{}
	var first error
	for onShared || onFresh {
		var got outcome
		select {
		case <-stalled.C:
			turn = r.turn
			continue
		case turn <- struct{}{}:
			turn = nil
			if waitsOn := on.Load(); waitsOn != nil && waitsOn.over() {
				<-r.turn // another lookup replaced it: this one is asked on the next
				continue
			}
			giveBack, tookTurn = r.hold(wait), true
			if onFresh = r.tasks.Go(func() { fresh <- r.onFresh(ctx, q) }); !onFresh {
				giveBack()
			}
			continue
		case got = <-shared:
			onShared = false
		case got = <-fresh:
			onFresh = false
			if got.err != nil {
				giveBack()
			}
		}
		if got.err == nil {
			r.patience.observe(got.took)
			if got.line != nil {
				r.settle(got.in, got.line, onShared)
			}
			return got.answer, nil
		}
		if first == nil {
			first = got.err
		}
		if !onShared && !again && ctx.Err() == nil {
			again, turn = true, nil
			if onShared = askShared(); !tookTurn {
				stalled.Reset(wait)
			}
		}
	}
	return nil, first
}

// hold keeps the turn that a lookup just took until it gives it back or has
// waited that long again: a name that no connection answers in time says
// nothing of the shared one (E6).
func (r *resolver) hold(wait time.Duration) (giveBack func()) {
	var once sync.Once
	back := func() { once.Do(func() { <-r.turn }) }
	held := r.tasks.After(wait, back)
	return func() {
		held.Stop()
		back()
	}
}

func (r *resolver) onShared(ctx context.Context, q query, on *atomic.Pointer[line]) outcome {
	started := time.Now()
	line, err := r.era().sharedLine(ctx, r)
	if err != nil {
		return outcome{err: err}
	}
	on.Store(line)
	a, err := line.ask(ctx, q)
	return outcome{answer: a, err: err, took: time.Since(started)}
}

func (r *resolver) onFresh(ctx context.Context, q query) outcome {
	started, in := time.Now(), r.era()
	line, err := in.open(ctx, r)
	if err != nil {
		return outcome{err: err}
	}
	a, err := line.ask(ctx, q)
	if err != nil {
		line.end()
	}
	return outcome{answer: a, err: err, took: time.Since(started), line: line, in: in}
}

// settle decides what becomes of a new connection that answered: it replaces
// the shared one if that one still kept its lookup waiting.
func (r *resolver) settle(in *era, line *line, sharedWaits bool) {
	if !in.replace(line, sharedWaits) {
		line.end()
		return
	}
	r.warn("the connection the lookups share stalled, a new one answered first and took its place")
}

func (r *resolver) era() *era {
	r.access.Lock()
	defer r.access.Unlock()
	return r.now
}

// reset ends every connection, so the next lookup opens a new one. A lookup
// under way is asked once more there.
func (r *resolver) reset() {
	r.access.Lock()
	before := r.now
	r.now = newEra()
	r.access.Unlock()
	before.end()
}

// close ends every connection for good.
func (r *resolver) close() {
	r.era().end()
}
