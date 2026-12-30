package proxy

import (
	"context"
	"sync"
)

// knocks is how many connections wait at once until the proxy takes them. A
// system keeps only so many waiting at a port: 128 on iOS and macOS, and in an
// app on Android. Apple's systems reset one more. Linux doesn't answer it, and
// it comes again a second later.
const knocks = 64

// door lets so many knock, and the others wait here for their turn.
type door struct {
	once  sync.Once
	turns chan struct{}
}

// enter waits for a turn. It is over with leave, which may be called again.
func (d *door) enter(ctx context.Context) (leave func(), err error) {
	d.once.Do(func() { d.turns = make(chan struct{}, knocks) })
	select {
	case d.turns <- struct{}{}:
		return sync.OnceFunc(func() { <-d.turns }), nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
