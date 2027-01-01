package dxtun

import (
	"net"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"

	"github.com/UnboundTechCo/dxtun/split"
	"github.com/UnboundTechCo/dxtun/tunneltest"
)

// asks has an app ask many servers at once from one socket, as a list of servers
// does.
func (w *world) asks(t testing.TB, servers int) {
	t.Helper()
	app, err := w.phone.ListenUDP()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { app.Close() })
	for i := range servers {
		server := netip.AddrPortFrom(netip.AddrFrom4([4]byte{93, 184, byte(i >> 8), byte(i)}), 27015)
		app.WriteTo([]byte("how are you"), net.UDPAddrFromAddrPort(server))
	}
}

// D9: a socket that asks hundreds of servers at once reaches them all. They wait
// until its way is open, and its program is looked for once and not for each.
func TestAListOfServers(t *testing.T) {
	var looked atomic.Int64
	w := newWorld(t, func(c *Config) {
		c.Own = split.NewApps([]string{"core"}, false, nil)
		c.Owner = func(string, netip.AddrPort, netip.AddrPort) string {
			looked.Add(1)
			time.Sleep(10 * time.Millisecond) // on a slow computer with many sockets
			return ""
		}
	})
	w.core.Delay(5 * time.Millisecond)
	const servers = 500
	w.asks(t, servers)
	if !tunneltest.Within(soon, func() bool { return len(w.core.Packets()) == servers }) {
		t.Errorf("%d of %d servers were asked", len(w.core.Packets()), servers)
	}
	if looked := looked.Load(); looked > servers/10 {
		t.Errorf("the program was looked for %d times", looked)
	}
}

// D9: what waits is limited all the same, by its size.
func TestNotEverythingWaits(t *testing.T) {
	w := newWorld(t, nil)
	w.core.Silence(true)
	app := w.talk(t, "192.0.2.1:7")
	for range 1000 {
		app.Write(make([]byte, 1000))
	}
	time.Sleep(50 * time.Millisecond)
	k := w.talks.of(w.only(t))
	k.access.Lock()
	defer k.access.Unlock()
	if len(k.waiting) < early || k.size > roomy.waiting {
		t.Errorf("%d datagrams with %d bytes wait, at most %d may", len(k.waiting), k.size, roomy.waiting)
	}
}
