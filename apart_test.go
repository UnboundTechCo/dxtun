//go:build unix

package dxtun

import (
	"io"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/UnboundTechCo/dxtun/tunneltest"
)

// D4: every server is reached that one app socket sends to, QUIC servers and
// others in any order, and each is heard.
func TestServersAreApart(t *testing.T) {
	w := newWorld(t, nil)
	app, err := w.phone.ListenUDP()
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	asked := []string{"192.0.2.5:53", "192.0.2.1:443", "192.0.2.2:443", "192.0.2.3:3478", "192.0.2.4:3478", "192.0.2.1:443"}
	for _, server := range asked {
		app.SetDeadline(time.Now().Add(soon))
		app.WriteTo([]byte("hello"), net.UDPAddrFromAddrPort(netip.MustParseAddrPort(server)))
		if strings.HasSuffix(server, ":53") {
			continue // answers nothing but lookups
		}
		answer := make([]byte, 100)
		if _, from, err := app.ReadFrom(answer); err != nil || from.String() != server {
			t.Errorf("asked %s, heard from %v, %v", server, from, err)
		}
	}
	for _, server := range asked { // the first one gave no answer, so it may still be on its way
		reached := func() bool { return slices.Contains(w.core.Packets(), netip.MustParseAddrPort(server)) }
		if !tunneltest.Within(soon, reached) {
			t.Errorf("%s was not reached: %v", server, w.core.Packets())
		}
	}
}

// D4: everyone hears from the one they asked, also when the proxy has a thousand
// ports open. Linux gives some of them out twice (SharePorts), a Mac none. A
// single datagram may get lost while the second one is given back, so an app
// asks again, as they all do.
func TestNoPortForTwo(t *testing.T) {
	w := newWorld(t, nil)
	const count = 1000
	var lost atomic.Int32
	inParallel(count, 60, func(i int) {
		conn, err := w.phone.UDP(t.Context(), i)
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.Close()
		for range 3 {
			conn.SetDeadline(time.Now().Add(soon / 3))
			io.WriteString(conn, "hello")
			if _, err = conn.Read(make([]byte, 100)); err == nil {
				return
			}
		}
		lost.Add(1)
	})
	if lost.Load() > 0 {
		t.Errorf("%d of %d heard nothing\n%s", lost.Load(), count, w.watched.log())
	}
}
