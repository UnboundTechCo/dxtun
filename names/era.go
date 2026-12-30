package names

import (
	"context"
	"sync"
)

// era is the time from one reset to the next. Every connection opened in it
// ends with it.
type era struct {
	ctx context.Context
	end context.CancelFunc

	access  sync.Mutex
	shared  *line
	opening *opening
}

// opening is a shared connection under way, for all lookups that wait for it.
type opening struct {
	done chan struct{}
	line *line
	err  error
}

func newEra() *era {
	e := &era{}
	e.ctx, e.end = context.WithCancel(context.Background())
	return e
}

// open opens a connection to the resolver, for as long as the era lasts.
func (e *era) open(ctx context.Context, r *resolver) (*line, error) {
	ctx, cancel := context.WithTimeout(ctx, lookupTime)
	defer cancel()
	defer context.AfterFunc(e.ctx, cancel)()
	conn, err := r.dial(ctx)
	if err != nil {
		return nil, err
	}
	line := newLine(conn, r)
	forget := r.tasks.When(e.ctx, line.end)
	if !r.tasks.Go(func() { line.read(); forget() }) {
		line.end()
		return nil, errGaveUp
	}
	return line, nil
}

// sharedLine is the connection that all lookups share, opened if there is
// none.
func (e *era) sharedLine(ctx context.Context, r *resolver) (*line, error) {
	e.access.Lock()
	if e.shared != nil && !e.shared.over() {
		defer e.access.Unlock()
		return e.shared, nil
	}
	under := e.opening
	if under == nil {
		under = &opening{done: make(chan struct{})}
		if !r.tasks.Go(func() { e.openShared(under, r) }) {
			e.access.Unlock()
			return nil, errGaveUp
		}
		e.opening = under
	}
	e.access.Unlock()
	select {
	case <-under.done:
		return under.line, under.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (e *era) openShared(under *opening, r *resolver) {
	// It is for more than the lookup that needed it first.
	under.line, under.err = e.open(context.Background(), r)
	e.access.Lock()
	defer e.access.Unlock()
	if e.opening == under {
		e.opening = nil
		e.shared = under.line
	}
	close(under.done)
}

// replace makes line the shared connection, unless that one works: it is
// there, and did not keep the lookup waiting.
func (e *era) replace(line *line, sharedWaits bool) bool {
	e.access.Lock()
	defer e.access.Unlock()
	before := e.shared
	if !sharedWaits && before != nil && !before.over() {
		return false
	}
	e.shared, e.opening = line, nil
	if before != nil && before != line {
		before.end()
	}
	return true
}
