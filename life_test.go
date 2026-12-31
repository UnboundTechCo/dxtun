//go:build unix

package dxtun

import (
	"net"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"

	"github.com/UnboundTechCo/dxtun/device"
	"github.com/UnboundTechCo/dxtun/tunneltest"
)

// H2: a reset ends what is open, tells the apps, and the tunnel goes on.
func TestReset(t *testing.T) {
	w := newWorld(t, nil)
	server, call := w.dial(t, "192.0.2.1:7"), w.talk(t, "192.0.2.1:7")
	echo(t, server, "hello")
	echo(t, call, "hello")
	w.resolve(t, tunneltest.DNS.String(), "a.example.", dnsmessage.TypeA)
	w.Reset()
	started := time.Now()
	if _, err := server.Read(make([]byte, 1)); err == nil || !strings.Contains(err.Error(), "reset") || time.Since(started) > time.Second {
		t.Errorf("the app got %v after %v", err, time.Since(started))
	}
	if !tunneltest.Within(soon, func() bool { return w.core.Connections() == 0 }) {
		t.Errorf("%d connections to the proxy are still open", w.core.Connections())
	}
	echo(t, w.dial(t, "192.0.2.1:7"), "hello again")
	echo(t, call, "hello again")
	if first(w.resolve(t, tunneltest.DNS.String(), "a.example.", dnsmessage.TypeA)) == "" {
		t.Error("no lookups after a reset")
	}
	if streams := w.core.Streams(); len(streams) != 4 {
		t.Errorf("the lookup did not go to the resolver again: %v", streams)
	}
}

// H2, C8: a download that goes past the tunnel goes on, whatever the proxy is
// served by now. The app and Close still end it.
func TestAResetLeavesADirectConnectionOpen(t *testing.T) {
	w := newWorld(t, nil)
	outside, through := w.dial(t, home(t)), w.dial(t, "192.0.2.1:7")
	echo(t, outside, "hello")
	echo(t, through, "hello")
	for range 2 {
		w.Reset()
		echo(t, outside, "hello again")
	}
	if _, err := through.Read(make([]byte, 1)); err == nil {
		t.Error("the connection through the proxy is still open")
	}
	if !tunneltest.Within(soon, func() bool { return w.flows.count() == 1 }) {
		t.Errorf("%d connections are open", w.flows.count())
	}
	w.Close()
	if _, err := outside.Read(make([]byte, 1)); err == nil {
		t.Error("open after Close")
	}
}

// H2: what is on its way during a reset ends with it.
func TestResetDuringAConnect(t *testing.T) {
	w := newWorld(t, nil)
	w.core.Silence(true)
	time.AfterFunc(100*time.Millisecond, w.Reset)
	w.refused(t, "192.0.2.1:80")
}

// H6, H2, B5: an app that asks for a connection and never answers holds nothing for
// long. A reset ends it, and Close, which is checked at the end of every test.
func TestAnAppThatNeverAnswers(t *testing.T) {
	w := newWorld(t, nil)
	for round, end := range []func(){w.Reset, func() {}} {
		for i := range 10 {
			w.phone.Knock(uint16(1000+100*round+i), "192.0.2.1:7")
		}
		if !tunneltest.Within(soon, func() bool { return w.core.Connections() == 10 }) {
			t.Fatalf("%d connections to the proxy", w.core.Connections())
		}
		time.Sleep(20 * time.Millisecond) // until the app was asked
		end()
		if round == 0 && !tunneltest.Within(time.Second, func() bool { return w.core.Connections() == 0 }) {
			t.Errorf("%d connections after a reset", w.core.Connections())
		}
	}
}

// B5, A2: after Close nothing takes the packets any more, so the next tunnel
// on the same interface works at once.
func TestCloseAndStartAgain(t *testing.T) {
	w := newWorld(t, nil)
	conn := w.dial(t, "192.0.2.1:7")
	echo(t, conn, "hello")
	for range 5 {
		w.Close()
		if w.Err() != nil {
			t.Errorf("ended with %v", w.Err())
		}
		borrowed, err := device.Borrow(w.phone.Descriptor)
		if err != nil {
			t.Fatal(err)
		}
		config := w.config
		config.Device = borrowed
		tunneltest.FewWorkers(func() { w.Tunnel, err = Start(config) })
		if err != nil {
			t.Fatal(err)
		}
		started := time.Now()
		echo(t, w.dial(t, "192.0.2.1:7"), "hello")
		if took := time.Since(started); took > time.Second {
			t.Errorf("the first connection took %v", took)
		}
	}
	if _, err := conn.Read(make([]byte, 1)); err == nil {
		t.Error("the first tunnel's connection is still open")
	}
}

// Nothing runs while nothing happens: an idle phone is not woken. The tests
// before may have left something that still ends, so one calm second is enough.
func TestIdleCostsNothing(t *testing.T) {
	w := newWorld(t, nil)
	conns := []net.Conn{w.dial(t, "192.0.2.1:7"), w.talk(t, "192.0.2.1:7")}
	for _, conn := range conns {
		echo(t, conn, "hello")
	}
	var used time.Duration
	calm := func() bool {
		before := busy(t)
		time.Sleep(time.Second)
		used = busy(t) - before
		return tunneltest.Racing || used < 10*time.Millisecond
	}
	if !tunneltest.Within(2*soon, calm) {
		t.Errorf("%v of processor time in a second without traffic", used)
	}
}
