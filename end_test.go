//go:build unix

package dxtun

import (
	"errors"
	"net/netip"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/UnboundTechCo/dxtun/device"
	"github.com/UnboundTechCo/dxtun/split"
)

// The system may take the interface away. The tunnel ends and says why.
func TestTheInterfaceGoes(t *testing.T) {
	broken := &breaking{read: make(chan struct{})}
	w := newWorld(t, func(c *Config) { broken.Device, c.Device = c.Device, broken })
	if w.Err() != nil {
		t.Error("it has an error while it runs")
	}
	broken.breaks.Store(true)
	w.talk(t, "192.0.2.1:7").Write([]byte("wake up"))
	select {
	case <-w.Done():
	case <-time.After(soon):
		t.Fatal("it runs on")
	}
	if !errors.Is(w.Err(), errBroken) || !strings.Contains(w.watched.log(), "VPN interface") {
		t.Errorf("ended with %v, logged %q", w.Err(), w.watched.log())
	}
}

var errBroken = errors.New("taken away")

type breaking struct {
	device.Device
	read   chan struct{}
	breaks atomic.Bool
}

func (b *breaking) Read(frames [][]byte) ([][]byte, error) {
	packets, err := b.Device.Read(frames)
	if b.breaks.Load() {
		return nil, errBroken
	}
	return packets, err
}

// A3: a bug ends the tunnel, not the app.
func TestABug(t *testing.T) {
	crashed := make(chan any, 9)
	w := newWorld(t, func(c *Config) {
		c.Own = split.NewApps([]string{"core"}, false, nil)
		c.Owner = func(string, netip.AddrPort, netip.AddrPort) string { panic("a bug") }
		c.Crashed = func(cause any, stack []byte) {
			if strings.Contains(string(stack), "end_test.go") {
				crashed <- cause
			}
		}
	})
	w.talk(t, "192.0.2.1:7").Write([]byte("hello"))
	select {
	case cause := <-crashed:
		if cause != "a bug" {
			t.Errorf("crashed with %v", cause)
		}
	case <-time.After(soon):
		t.Fatal("nobody heard of it")
	}
	<-w.Done()
	if !errors.Is(w.Err(), ErrBug) {
		t.Errorf("ended with %v", w.Err())
	}
}

// H3: a tunnel ends although something of the system's hangs. After a bug,
// another engine waits for that to take over, however long the report takes.
func TestEndWhileSomethingHangs(t *testing.T) {
	if testing.Short() {
		t.Skip("takes as long as Close may")
	}
	const buggy = "192.0.2.1:7"
	for what, end := range map[string]func(*world){
		"by Close":  func(w *world) { w.Close() },
		"for a bug": func(w *world) { w.talk(t, buggy).Write([]byte("hello")); <-w.Done() },
	} {
		hangs, over := make(chan struct{}), make(chan struct{})
		w := newWorld(t, func(c *Config) {
			c.Prepare = func(string, uintptr) error { close(hangs); <-over; return nil }
			c.Own = split.NewApps([]string{"core"}, false, nil)
			c.Owner = func(_ string, _, destination netip.AddrPort) string {
				if destination.String() == buggy {
					panic("a bug")
				}
				return ""
			}
			c.Crashed = func(any, []byte) { <-over }
		})
		w.talk(t, "192.168.1.1:7").Write([]byte("hello"))
		<-hangs
		started := time.Now()
		end(w)
		if took := time.Since(started); took < closeWithin || took > closeWithin+time.Second {
			t.Errorf("%s it took %v", what, took)
		}
		close(over)
	}
}

// B5, H3: an interface that hangs is closed too, and nobody reads it any more.
// That nothing runs on is checked at the end of every test.
func TestEndWhileTheInterfaceHangs(t *testing.T) {
	if testing.Short() {
		t.Skip("takes as long as Close may")
	}
	hanging := &hanging{closed: make(chan struct{})}
	w := newWorld(t, func(c *Config) { hanging.Device, c.Device = c.Device, hanging })
	echo(t, w.dial(t, "192.0.2.1:7"), "hello")
	hanging.hangs.Store(true)
	started := time.Now()
	w.Close()
	if took := time.Since(started); took < closeWithin || took > closeWithin+time.Second {
		t.Errorf("it took %v", took)
	}
}

// hanging is an interface that takes no packet any more until it is closed.
type hanging struct {
	device.Device
	hangs  atomic.Bool
	once   sync.Once
	closed chan struct{}
}

func (h *hanging) Write(frame []byte) error {
	if h.hangs.Load() {
		<-h.closed
		return os.ErrClosed
	}
	return h.Device.Write(frame)
}

func (h *hanging) Close() error {
	h.once.Do(func() { close(h.closed) })
	return h.Device.Close()
}

// A3: a bug in what ends the tunnel doesn't end the app either.
func TestABugWhileItEnds(t *testing.T) {
	crashed, failing := make(chan any, 1), &failing{}
	w := newWorld(t, func(c *Config) {
		failing.Device, c.Device = c.Device, failing
		c.Crashed = func(cause any, _ []byte) { crashed <- cause }
	})
	echo(t, w.dial(t, "192.0.2.1:7"), "hello")
	w.Close()
	if cause := <-crashed; cause != "a bug" {
		t.Errorf("crashed with %v", cause)
	}
	if err := failing.Write(make([]byte, 100)); !errors.Is(err, os.ErrClosed) { // B5
		t.Errorf("the interface is still open: %v", err)
	}
}

// failing is an interface that breaks down the first time it is closed.
type failing struct {
	device.Device
	closed atomic.Bool
}

func (f *failing) Close() error {
	if !f.closed.Swap(true) {
		panic("a bug")
	}
	return f.Device.Close()
}
