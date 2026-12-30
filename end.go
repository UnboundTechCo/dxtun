package dxtun

import "time"

// handler is a Tunnel towards its stack.
type handler Tunnel

// Failed ends the tunnel when its interface is gone.
func (h *handler) Failed(err error) {
	t := (*Tunnel)(h)
	go t.end(err)
	t.journal.warn("the VPN interface can't be read any more: " + reason(err))
}

// crashed ends the tunnel first: the report may take its time.
func (t *Tunnel) crashed(cause any, stack []byte) {
	go t.end(ErrBug)
	t.config.Crashed(cause, stack)
}

// Close ends the tunnel and waits until nothing of it runs any more, but not
// for long: something of the system's may hang, and the interface is closed by
// then (H3).
func (t *Tunnel) Close() { t.end(nil) }

// Done is closed once the tunnel has ended, by Close or by itself. That takes
// no longer than Close does.
func (t *Tunnel) Done() <-chan struct{} { return t.done }

// Err says why the tunnel ended by itself. It is nil before that, and after
// a Close.
func (t *Tunnel) Err() error {
	select {
	case <-t.done:
		return t.err
	default:
		return nil
	}
}

// end ends the tunnel because of err. Who calls it later waits for the first.
func (t *Tunnel) end(err error) {
	t.closing.Do(func() {
		t.err = err
		ended := make(chan struct{})
		go func() {
			defer close(ended)
			defer t.tasks.Catch()
			t.stop()
		}()
		select {
		case <-ended:
		case <-time.After(closeWithin):
			// Whatever hangs, nobody may read the interface any more (B5).
			go t.config.Device.Close()
			t.config.Log("the tunnel is closed, but something of it still hangs")
		}
		close(t.done)
	})
}

func (t *Tunnel) stop() {
	defer t.config.Device.Close() // also after a bug in one of these
	t.tasks.Close()
	t.access.Lock()
	t.next()
	t.access.Unlock()
	t.flows.cut()
	t.talks.reset()
	if t.names != nil { // nil if it never came so far
		t.names.Close()
	}
	if t.stack != nil {
		t.stack.Close()
	}
	t.tasks.Wait()
}
