package relay

import (
	"errors"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/UnboundTechCo/dxtun/clock"
	"github.com/UnboundTechCo/dxtun/socket"
)

// Flow is one connection on its way through the tunnel.
type Flow struct {
	relay          *Relay
	app            App
	remote         *net.TCPConn
	sent, received Count

	moved   clock.Last // when bytes did last
	records records
	given   atomic.Bool // whether the app has the last of them, and a whole answer
	over    sync.Once

	access sync.Mutex
	halves int // how many sides have nothing more to send
	watch  *time.Timer
}

// Flow joins app with remote. Nothing moves before Run.
func (r *Relay) Flow(app App, remote *net.TCPConn, sent, received Count) *Flow {
	return &Flow{relay: r, app: app, remote: remote, sent: sent, received: received, moved: clock.Now()}
}

// Run moves the bytes until both sides are done, and closes both. first is
// what was already read from the app.
func (f *Flow) Run(first []byte) {
	upwards := make(chan struct{})
	started := f.relay.tasks.Go(func() {
		defer close(upwards)
		f.half(f.up(first))
	})
	if !started {
		close(upwards)
		f.Cut()
	}
	f.half(f.down())
	<-upwards
	f.app.Close()
	f.remote.Close()
}

// Cut ends the connection at once, on both sides.
func (f *Flow) Cut() {
	f.over.Do(func() {
		f.app.Abort()
		// Without this the other end would take what is still under way for
		// all there was.
		f.remote.SetLinger(0)
		f.remote.Close()
	})
}

// Idle is how long no byte has moved.
func (f *Flow) Idle() time.Duration { return f.moved.Ago() }

// Waits tells whether the app waits for an answer, for the rest of one, or still
// has to take it.
func (f *Flow) Waits() bool { return !f.given.Load() }

// up moves what the app sends.
func (f *Flow) up(first []byte) error {
	if len(first) > 0 {
		if err := f.toRemote(first); err != nil {
			return err
		}
	}
	for {
		f.app.Wait()
		if err := f.upOnce(); err != nil {
			if errors.Is(err, io.EOF) {
				return f.remote.CloseWrite()
			}
			return err
		}
	}
}

func (f *Flow) upOnce() error {
	buffer := f.relay.buffers.Take()
	defer f.relay.buffers.Return(buffer)
	size, err := f.app.Read(*buffer)
	if size > 0 {
		if err := f.toRemote((*buffer)[:size]); err != nil {
			return err
		}
	}
	return err
}

func (f *Flow) toRemote(bytes []byte) error {
	f.moved.Again()
	f.given.Store(false)
	_, err := f.remote.Write(bytes)
	if err == nil {
		f.sent(len(bytes))
	}
	return err
}

// down moves what comes back.
func (f *Flow) down() error {
	reader, err := socket.NewReader(f.remote, f.relay.buffers, 0)
	if err != nil {
		return err
	}
	for {
		buffer, size, err := reader.Next()
		if err != nil {
			return err
		}
		err = f.toApp((*buffer)[:size])
		f.relay.buffers.Return(buffer)
		if err != nil {
			return err
		}
		if size == 0 {
			return nil
		}
	}
}

// toApp gives the app bytes that came back, none being the end.
func (f *Flow) toApp(bytes []byte) error {
	if len(bytes) == 0 {
		return f.app.CloseWrite()
	}
	f.moved.Again()
	f.given.Store(false)
	_, err := f.app.Write(bytes)
	if err == nil {
		f.given.Store(f.records.whole(bytes))
		f.received(len(bytes))
	}
	return err
}

// half notes that one way ended, with err unless it came to its end. The other
// way may go on, as long as it moves.
func (f *Flow) half(err error) {
	if err != nil {
		f.Cut()
	}
	f.access.Lock()
	defer f.access.Unlock()
	f.halves++
	if f.halves == 1 {
		f.watch = f.relay.tasks.After(f.relay.leftOver, f.look)
	} else {
		f.watch.Stop()
	}
}

// look ends a connection with one side left once that one fell silent.
func (f *Flow) look() {
	f.access.Lock()
	defer f.access.Unlock()
	if f.halves > 1 {
		return
	}
	if left := f.relay.leftOver - f.Idle(); left > 0 {
		f.watch.Reset(left)
		return
	}
	f.Cut()
}
