package proxy

import (
	"context"
	"errors"
	"io"
	"net"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

// hesitating is a proxy that takes one connection for each word on take, and
// never answers a request. It says on came when there is one more to take.
func hesitating(t *testing.T) (proxy *Proxy, came <-chan bool, take chan<- bool) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	arrived, taken := make(chan bool, 10*callers), make(chan bool)
	go func() {
		for conn, err := listener.Accept(); err == nil; conn, err = listener.Accept() {
			go func() {
				defer conn.Close()
				io.ReadFull(conn, make([]byte, 3))
				arrived <- true
				select {
				case <-taken:
					conn.Write([]byte{version, noPassword})
					io.Copy(io.Discard, conn)
				case <-t.Context().Done():
				}
			}()
		}
	}()
	return &Proxy{Address: listener.Addr().(*net.TCPAddr).AddrPort()}, arrived, taken
}

// D6: only so many wait at the proxy. The next one comes once it took one,
// though that one's request has no answer yet, and whoever waits can give up.
func TestOnlySoManyKnock(t *testing.T) {
	proxy, came, take := hesitating(t)
	comes := func(count int) {
		t.Helper()
		for range count {
			select {
			case <-came:
			case <-time.After(5 * time.Second):
				t.Fatal("nobody comes")
			}
		}
		select {
		case <-came:
			t.Fatalf("more than %d wait to be taken", callers)
		case <-time.After(20 * time.Millisecond):
		}
	}
	const more = 10
	ctx, giveUp := context.WithCancel(t.Context())
	var wait sync.WaitGroup
	for range callers + more {
		wait.Go(func() {
			if _, err := proxy.Connect(ctx, address("93.184.216.34:80")); !errors.Is(err, context.Canceled) {
				t.Errorf("given up while it waited, and got %v", err)
			}
		})
	}
	comes(callers)
	for range more {
		take <- true
		comes(1)
	}
	short, cancel := context.WithTimeout(ctx, 20*time.Millisecond)
	defer cancel()
	if _, err := proxy.Connect(short, address("93.184.216.34:80")); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("no turn in time, and got %v", err)
	}
	giveUp()
	wait.Wait()
	if knocking, waiting := proxy.door.knocking, proxy.door.waiting; knocking != 0 || waiting != 0 {
		t.Errorf("%d knock and %d wait after the end", knocking, waiting)
	}
}

// D6, D7: whoever the system let in makes way for the next one to knock, until
// so many wait that there is no more room at the proxy.
func TestOnlyAFewKnockAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var d door
		knocking := make(chan func(), callers)
		for range callers + 1 {
			go func() {
				if heard, _, err := d.enter(t.Context()); err == nil {
					knocking <- heard
				}
			}()
		}
		for in := range callers {
			synctest.Wait()
			if want := min(knocks, callers-in); len(knocking) != want {
				t.Fatalf("%d knock while %d are in, not %d", len(knocking), in, want)
			}
			(<-knocking)()
		}
		synctest.Wait()
		if len(knocking) > 0 {
			t.Errorf("one more knocks where %d wait", callers)
		}
	})
}

// D7: first come, first served. But who waits long lets the others go first,
// and among those that do the newest does. Who gave up is left out.
func TestWhoGoesFirst(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var d door
		taken := knockAll(t, &d)
		entered := make(chan string, knocks)
		comes := func(ctx context.Context, who string) {
			go func() {
				if _, _, err := d.enter(ctx); err == nil {
					entered <- who
				}
			}()
			synctest.Wait()
		}
		impatient, giveUp := context.WithCancel(t.Context())
		comes(t.Context(), "an old one")
		comes(t.Context(), "one not so old")
		time.Sleep(fresh)
		comes(impatient, "one that gives up")
		comes(t.Context(), "a new one")
		comes(t.Context(), "the newest")
		giveUp()
		for i, want := range []string{"a new one", "the newest", "one not so old", "an old one"} {
			taken[i]()
			taken[i]() // counts once
			synctest.Wait()
			if len(entered) != 1 {
				t.Fatalf("%d went in instead of %s", len(entered), want)
			}
			if got := <-entered; got != want {
				t.Errorf("%s went in before %s", got, want)
			}
		}
	})
}

// D7: a turn that comes at the moment when somebody gives up isn't lost.
func TestATurnForWhoIsGone(t *testing.T) {
	var d door
	for range 1000 {
		all := knockAll(t, &d)
		ctx, giveUp := context.WithCancel(t.Context())
		var wait sync.WaitGroup
		wait.Go(func() {
			if _, taken, err := d.enter(ctx); err == nil {
				taken()
			}
		})
		wait.Go(giveUp)
		for _, taken := range all {
			wait.Go(taken)
		}
		wait.Wait()
		if d.knocking != 0 || d.waiting != 0 || len(d.line) != 0 {
			t.Fatalf("%d knock, %d wait and %d are in line after the end", d.knocking, d.waiting, len(d.line))
		}
	}
}

// knockAll has as many knock as may, and gives what ends each of their turns.
func knockAll(t *testing.T, d *door) (all [knocks]func()) {
	t.Helper()
	for i := range all {
		_, taken, err := d.enter(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		all[i] = taken
	}
	return all
}
