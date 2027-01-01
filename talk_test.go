package dxtun

import (
	"bytes"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/UnboundTechCo/dxtun/tunneltest"
)

// D3, D4, I1: one app socket has one way out for everyone it talks to, and
// hears from strangers too, as calls and games need. A QUIC server has one of
// its own.
func TestOneWayOutForAll(t *testing.T) {
	w := newWorld(t, nil)
	app, err := w.phone.ListenUDP()
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	app.SetDeadline(time.Now().Add(soon))
	from := map[string]bool{}
	for i, to := range []string{"192.0.2.1:443", "192.0.2.2:5000", "192.0.2.3:9000"} {
		app.WriteTo(fmt.Appendf(nil, "hello %d", i), net.UDPAddrFromAddrPort(netip.MustParseAddrPort(to)))
	}
	buffer := make([]byte, 100)
	for range 4 {
		_, source, err := app.ReadFrom(buffer)
		if err != nil {
			t.Fatal(err)
		}
		from[source.String()] = true
	}
	for _, want := range []string{"192.0.2.1:443", "192.0.2.2:5000", tunneltest.Stranger.String(), "192.0.2.3:9000"} {
		if !from[want] {
			t.Errorf("nothing came from %s: %v", want, from)
		}
	}
	w.watched.counted(t, func() bool {
		slices.Sort(w.watched.ports)
		return fmt.Sprint(w.watched.ports) == "[443 5000]" && w.watched.udpUp == 21 && w.watched.udpDown == 28
	})
	if count := w.core.Connections(); count != 2 {
		t.Errorf("%d connections to the proxy", count)
	}
}

// L: datagrams that don't fit into one packet, both ways, in one piece again. Through
// the proxy and around it.
func TestLargeDatagrams(t *testing.T) {
	w := newWorld(t, nil)
	for _, address := range []string{"192.0.2.1:7", home(t)} {
		app := w.talk(t, address)
		for _, size := range []int{0, 1, 4036, 4037, 9000} {
			sent := bytes.Repeat([]byte{7}, size)
			if _, err := app.Write(sent); err != nil {
				t.Fatal(err)
			}
			back := make([]byte, 1<<16)
			got, err := app.Read(back)
			if err != nil || !bytes.Equal(back[:got], sent) {
				t.Errorf("%s: %d bytes came back as %d, %v", address, size, got, err)
			}
		}
	}
}

// C10, D3: with a proxy that carries no UDP an app is told at once, each time,
// and so falls back to TCP.
func TestProxyWithoutUDP(t *testing.T) {
	w := newWorld(t, nil)
	w.core.WithoutUDP(true)
	for range 5 {
		started := time.Now()
		app := w.talk(t, "192.0.2.1:443")
		app.Write([]byte("hello"))
		if _, err := app.Read(make([]byte, 10)); err == nil || !strings.Contains(err.Error(), "refused") || time.Since(started) > time.Second {
			t.Errorf("got %v after %v", err, time.Since(started))
		}
	}
	if count := len(w.core.Packets()); count > 0 || w.watched.log() != "" {
		t.Errorf("%d packets, log %q", count, w.watched.log())
	}
	// After a reset it may be another proxy, that does.
	w.core.WithoutUDP(false)
	w.Reset()
	echo(t, w.talk(t, "192.0.2.1:443"), "hello")
}

// C5, D5: refused, whatever the reason.
func TestRefusedDatagrams(t *testing.T) {
	w := newWorld(t, nil)
	refused := func(address string) {
		t.Helper()
		app := w.talk(t, address)
		for range 3 {
			app.Write([]byte("hello"))
			if _, err := app.Read(make([]byte, 10)); err == nil || !strings.Contains(err.Error(), "refused") {
				t.Errorf("%s: %v", address, err)
			}
		}
	}
	refused("[2606:2800:220:1::1]:443")
	refused("172.18.0.2:853")
	w.core.Close()
	refused("192.0.2.1:443")
	if log := w.watched.log(); !strings.HasPrefix(log, "no way through the proxy: "+errNoListener.Error()) {
		t.Errorf("logged %q", log)
	}
}

// The proxy may end what it carries. The app's next datagram opens it anew.
func TestTheProxyEndsIt(t *testing.T) {
	w := newWorld(t, nil)
	app := w.talk(t, "192.0.2.1:7")
	echo(t, app, "hello")
	w.core.CutConnections()
	if !tunneltest.Within(soon, func() bool { return w.talks.opened.count() == 0 }) {
		t.Fatal("still open")
	}
	echo(t, app, "again")
}

// A socket that fell silent gives back what it holds, and works on later.
func TestSilenceEndsIt(t *testing.T) {
	w := newWorld(t, nil)
	app := w.talk(t, "192.0.2.1:7")
	echo(t, app, "hello")
	k := w.talks.of(w.only(t))
	if k.quiet != 5*time.Minute {
		t.Errorf("kept for %v", k.quiet)
	}
	k.look()
	if w.talks.opened.count() != 1 {
		t.Fatal("ended although it was used")
	}
	k.access.Lock()
	k.quiet = 0
	k.access.Unlock()
	k.look()
	if w.talks.opened.count() != 0 || !tunneltest.Within(soon, func() bool { return w.core.Connections() == 0 }) {
		t.Error("still open")
	}
	echo(t, app, "again")
}

// only gives who the one talk that is open is between.
func (w *world) only(t *testing.T) (between parties) {
	t.Helper()
	w.talks.access.Lock()
	defer w.talks.access.Unlock()
	if len(w.talks.all) != 1 {
		t.Fatalf("%d sockets talk", len(w.talks.all))
	}
	for between = range w.talks.all {
	}
	return between
}

func TestQuiet(t *testing.T) {
	for port, want := range map[uint16]time.Duration{443: time.Minute, 123: leastQuiet, 3478: 5 * time.Minute, 5000: 5 * time.Minute} {
		if got := quiet(port); got != want || got < leastQuiet {
			t.Errorf("port %d: %v", port, got)
		}
	}
}
