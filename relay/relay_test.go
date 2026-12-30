package relay

import (
	"bytes"
	"errors"
	"io"
	"net"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/UnboundTechCo/dxtun/task"
)

// loop is an app's connection made of a real one.
type loop struct{ *net.TCPConn }

func (loop) Wait() {}

func (l loop) Abort() {
	l.SetLinger(0)
	l.Close()
}

// link gives both ends of a connection over 127.0.0.1.
func link(t *testing.T) (near, far *net.TCPConn) {
	t.Helper()
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	near, err = net.DialTCP("tcp4", nil, listener.Addr().(*net.TCPAddr))
	if err != nil {
		t.Fatal(err)
	}
	far, err = listener.AcceptTCP()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { near.Close(); far.Close() })
	return near, far
}

type running struct {
	app, server    *net.TCPConn
	flow           *Flow
	sent, received atomic.Int64
	ended          chan struct{}
}

func start(t *testing.T, leftOver time.Duration, first []byte) *running {
	t.Helper()
	tasks := task.NewGroup(func(cause any, stack []byte) { t.Errorf("%v\n%s", cause, stack) })
	app, inside := link(t)
	outside, server := link(t)
	r := &running{app: app, server: server, ended: make(chan struct{})}
	r.flow = New(tasks, 32<<10, leftOver).Flow(loop{inside}, outside,
		func(n int) { r.sent.Add(int64(n)) }, func(n int) { r.received.Add(int64(n)) })
	go func() {
		defer close(r.ended)
		r.flow.Run(first)
	}()
	t.Cleanup(func() {
		r.flow.Cut()
		<-r.ended
		tasks.Wait()
	})
	return r
}

func (r *running) over(t *testing.T, within time.Duration) {
	t.Helper()
	select {
	case <-r.ended:
	case <-time.After(within):
		t.Fatal("still running")
	}
}

func TestBytesPassAndAreCounted(t *testing.T) {
	r := start(t, time.Minute, []byte("already read, "))
	big := bytes.Repeat([]byte("0123456789"), 100_000)
	go func() {
		r.app.Write(big)
		r.app.CloseWrite()
	}()
	got, err := io.ReadAll(r.server)
	if err != nil || !bytes.Equal(got, append([]byte("already read, "), big...)) {
		t.Fatalf("the server got %d bytes, %v", len(got), err)
	}
	// The app is done sending, and the answer still comes whole.
	go func() {
		r.server.Write(big)
		r.server.Close()
	}()
	got, err = io.ReadAll(r.app)
	if err != nil || !bytes.Equal(got, big) {
		t.Fatalf("the app got %d bytes, %v", len(got), err)
	}
	r.over(t, time.Second)
	if r.sent.Load() != int64(len(big)+14) || r.received.Load() != int64(len(big)) {
		t.Errorf("counted %d sent and %d received", r.sent.Load(), r.received.Load())
	}
}

// isReset tells whether the other side broke a connection off. Windows has a number
// of its own for that (WSAECONNRESET), which Go doesn't translate.
func isReset(err error) bool {
	return errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.Errno(10054))
}

func TestAResetPassesOn(t *testing.T) {
	for _, from := range []string{"server", "app"} {
		r := start(t, time.Minute, nil)
		here, there := r.server, r.app
		if from == "app" {
			here, there = r.app, r.server
		}
		here.SetLinger(0)
		here.Close()
		there.SetReadDeadline(time.Now().Add(time.Second))
		if _, err := there.Read(make([]byte, 1)); !isReset(err) {
			t.Errorf("after a reset by the %s, the other side got %v", from, err)
		}
		r.over(t, time.Second)
	}
}

func TestOneSideLeftEndsOnceItIsSilent(t *testing.T) {
	r := start(t, 200*time.Millisecond, nil)
	r.server.CloseWrite()
	started := time.Now()
	for time.Since(started) < 500*time.Millisecond {
		if _, err := r.app.Write([]byte("still sending")); err != nil {
			t.Fatalf("ended after %v although bytes moved: %v", time.Since(started), err)
		}
		time.Sleep(50 * time.Millisecond)
	}
	r.over(t, time.Second)
	if silent := r.flow.Idle(); silent < 200*time.Millisecond {
		t.Errorf("ended after only %v of silence", silent)
	}
}

func TestAQuietConnectionStays(t *testing.T) {
	r := start(t, 50*time.Millisecond, nil)
	time.Sleep(200 * time.Millisecond)
	r.app.Write([]byte("hello"))
	r.server.SetReadDeadline(time.Now().Add(time.Second))
	if n, err := r.server.Read(make([]byte, 10)); n != 5 {
		t.Errorf("got %d bytes, %v", n, err)
	}
	if r.flow.Idle() > 150*time.Millisecond {
		t.Errorf("idle for %v right after a byte moved", r.flow.Idle())
	}
}

// An app waits from what it says until it has all that was said to it.
func TestWaits(t *testing.T) {
	r := start(t, time.Minute, nil)
	wait := func(waits bool, when string) {
		t.Helper()
		for started := time.Now(); r.flow.Waits() != waits; time.Sleep(time.Millisecond) {
			if time.Since(started) > time.Second {
				t.Fatalf("%s the app waits: %v", when, !waits)
			}
		}
	}
	wait(true, "at first")
	r.app.Write([]byte("hello"))
	r.server.Read(make([]byte, 10))
	r.server.Write([]byte("hello yourself"))
	r.app.Read(make([]byte, 20))
	wait(false, "with its answer")
	r.app.Write([]byte("and"))
	wait(true, "after the next question")
	r.server.Write([]byte("that"))
	r.app.Read(make([]byte, 20))
	wait(false, "with the next answer")
	r.server.SetWriteDeadline(time.Now().Add(100 * time.Millisecond))
	r.server.Write(make([]byte, 16<<20))
	wait(true, "with a lot still to take")
}
