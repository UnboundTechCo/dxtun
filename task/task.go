// Package task runs the goroutines of a tunnel. It knows when all of them
// have ended, and a bug in one is reported instead of ending the app.
package task

import (
	"context"
	"runtime/debug"
	"sync"
	"time"
)

// Group is the goroutines that belong together.
type Group struct {
	crashed func(cause any, stack []byte)

	access  sync.Mutex
	running int
	ended   *sync.Cond
	closed  bool
}

// NewGroup makes a group that tells crashed about a panic in one of its
// goroutines, with the stack of it.
func NewGroup(crashed func(cause any, stack []byte)) *Group {
	g := &Group{crashed: crashed}
	g.ended = sync.NewCond(&g.access)
	return g
}

// Go runs work on a goroutine of its own. After Close it runs nothing any
// more and answers false.
func (g *Group) Go(work func()) bool {
	if !g.enter() {
		return false
	}
	go g.run(work)
	return true
}

// Do runs work here, on a goroutine that a library started, like Go does.
func (g *Group) Do(work func()) bool {
	if !g.enter() {
		return false
	}
	g.run(work)
	return true
}

// After runs work once that much time has passed, like Go does.
func (g *Group) After(wait time.Duration, work func()) *time.Timer {
	return time.AfterFunc(wait, func() { g.Do(work) })
}

// When runs work once ctx is done, also after Close, and gives what takes that
// back. Work has to be short: Wait doesn't wait for it.
func (g *Group) When(ctx context.Context, work func()) (stop func() bool) {
	return context.AfterFunc(ctx, func() {
		defer g.Catch()
		work()
	})
}

func (g *Group) enter() bool {
	g.access.Lock()
	defer g.access.Unlock()
	if !g.closed {
		g.running++
	}
	return !g.closed
}

func (g *Group) run(work func()) {
	defer func() {
		g.access.Lock()
		defer g.access.Unlock()
		g.running--
		g.ended.Broadcast()
	}()
	defer g.Catch()
	work()
}

// Catch, deferred, reports a panic instead of letting it end the app.
func (g *Group) Catch() {
	if cause := recover(); cause != nil {
		g.crashed(cause, debug.Stack())
	}
}

// Close lets no new goroutine start.
func (g *Group) Close() {
	g.access.Lock()
	defer g.access.Unlock()
	g.closed = true
}

// Wait waits until every goroutine has ended.
func (g *Group) Wait() {
	g.access.Lock()
	defer g.access.Unlock()
	for g.running > 0 {
		g.ended.Wait()
	}
}
