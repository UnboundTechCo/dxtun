package proxy

import (
	"context"
	"errors"
	"io"
	"net"
	"sync"
	"testing"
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
	arrived, taken := make(chan bool, 10*knocks), make(chan bool)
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
			t.Fatalf("more than %d wait to be taken", knocks)
		case <-time.After(20 * time.Millisecond):
		}
	}
	const more = 10
	ctx, giveUp := context.WithCancel(t.Context())
	var wait sync.WaitGroup
	for range knocks + more {
		wait.Go(func() {
			if _, err := proxy.Connect(ctx, address("93.184.216.34:80")); !errors.Is(err, context.Canceled) {
				t.Errorf("given up while it waited, and got %v", err)
			}
		})
	}
	comes(knocks)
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
	if left := len(proxy.door.turns); left > 0 {
		t.Errorf("%d turns are never over", left)
	}
}
