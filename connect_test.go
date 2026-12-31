//go:build unix

package dxtun

import (
	"context"
	"fmt"
	"io"
	"net"
	"testing"
	"time"

	"github.com/UnboundTechCo/dxtun/split"
	"github.com/UnboundTechCo/dxtun/tunneltest"
)

// C9, D1, D2, I1: a connection goes through the proxy, by address, counted.
func TestThroughTheProxy(t *testing.T) {
	w := newWorld(t, nil)
	conn := w.dial(t, "93.184.216.34:7")
	echo(t, conn, "hello there")
	if got := w.core.Streams(); len(got) != 1 || got[0].String() != "93.184.216.34:7" || len(w.core.Names()) > 0 {
		t.Errorf("the proxy was asked for %v, names %v", got, w.core.Names())
	}
	w.watched.counted(t, func() bool {
		return w.watched.connections == 1 && w.watched.sent == 11 && w.watched.received == 11
	})
}

// L: who closes first still gets the answer.
func TestHalfClose(t *testing.T) {
	w := newWorld(t, nil)
	conn := w.dial(t, "93.184.216.34:7")
	io.WriteString(conn, "the last words")
	conn.(interface{ CloseWrite() error }).CloseWrite()
	if back, err := io.ReadAll(conn); err != nil || string(back) != "the last words" {
		t.Errorf("got %q, %v", back, err)
	}
}

// L: a server that speaks first.
func TestServerSpeaksFirst(t *testing.T) {
	w := newWorld(t, nil)
	banner := make([]byte, len(tunneltest.Banner))
	if _, err := io.ReadFull(w.dial(t, "93.184.216.34:25"), banner); err != nil || string(banner) != tunneltest.Banner {
		t.Errorf("got %q, %v", banner, err)
	}
}

// C5, C10: refused at once, however many there are.
func TestRefusals(t *testing.T) {
	w := newWorld(t, nil)
	w.refused(t, "[2606:2800:220:1::1]:443")
	w.refused(t, "172.18.0.2:853") // C3
	w.refused(t, "93.184.216.34:81")
	for i := range 120 {
		w.refused(t, fmt.Sprintf("[2606:2800:220:1::%x]:443", i+1))
	}
	w.watched.did(func() {
		if w.watched.connections != 1 {
			t.Errorf("%d connections counted, want the one that got to the proxy", w.watched.connections)
		}
	})
}

// D5: no proxy, no waiting.
func TestNoProxy(t *testing.T) {
	w := newWorld(t, nil)
	w.core.Close()
	w.refused(t, "93.184.216.34:80")
	if log := w.watched.log(); log != "no way through the proxy: connection refused" {
		t.Errorf("logged %q", log)
	}
}

// C6: what a national filter answers with goes to the proxy, although it
// looks private.
func TestBlockPages(t *testing.T) {
	w := newWorld(t, nil)
	echo(t, w.dial(t, "10.10.34.35:7"), "hello")
	if len(w.core.Streams()) != 1 {
		t.Error("it did not go through the proxy")
	}
}

type listed map[string]bool

func (n listed) Contains(name string) bool { return n[name] }

// G1, G4: with a split by name, the first bytes tell where a connection goes
// whose name nobody asked for.
func TestNameFromTheFirstBytes(t *testing.T) {
	w := newWorld(t, func(c *Config) {
		c.Split = split.Split{Mode: split.Exclude, Names: []split.Names{listed{"direct.example": true}}}
	})
	request := "GET / HTTP/1.1\r\nHost: %s\r\n\r\n"
	// It goes direct, where nobody is at this address.
	conn := w.dial(t, "192.0.2.1:7")
	fmt.Fprintf(conn, request, "direct.example")
	time.Sleep(nameWithin)
	if len(w.core.Streams()) > 0 {
		t.Error("the excluded one went through the proxy")
	}
	echo(t, w.dial(t, "192.0.2.1:7"), fmt.Sprintf(request, "other.example"))
	if len(w.core.Streams()) != 1 {
		t.Errorf("the other one did not: %v", w.core.Streams())
	}
	// A server that speaks first is not kept waiting.
	started := time.Now()
	banner := make([]byte, len(tunneltest.Banner))
	io.ReadFull(w.dial(t, "192.0.2.1:25"), banner)
	if took := time.Since(started); string(banner) != tunneltest.Banner || took > nameWithin/2 {
		t.Errorf("%q after %v", banner, took)
	}
	// And neither is an app that waits itself, not for long.
	conn = w.dial(t, "192.0.2.1:7")
	time.Sleep(2 * nameWithin)
	echo(t, conn, "late")
}

// J1: one connection too many ends the one that was silent longest.
func TestTheLongestIdleGoes(t *testing.T) {
	w := newWorld(t, nil)
	w.flows.access.Lock()
	w.flows.most = 3
	w.flows.access.Unlock()
	conns := []net.Conn{}
	for range 3 {
		conns = append(conns, w.dial(t, "93.184.216.34:7"))
		time.Sleep(5 * time.Millisecond)
	}
	for _, i := range []int{0, 2, 1} {
		echo(t, conns[i], "hello")
		time.Sleep(5 * time.Millisecond)
	}
	echo(t, w.dial(t, "93.184.216.34:7"), "hello")
	if _, err := conns[0].Read(make([]byte, 1)); err == nil {
		t.Error("the longest idle is still open")
	}
	echo(t, conns[1], "hello")
	echo(t, conns[2], "hello")
}

// The app that gives up while the proxy is asked leaves nothing behind.
func TestTheAppGivesUp(t *testing.T) {
	w := newWorld(t, nil)
	w.core.Silence(true)
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if conn, err := w.phone.Dial(ctx, "93.184.216.34:80"); err == nil {
		conn.Close()
		t.Error("connected to a silent proxy")
	}
}
