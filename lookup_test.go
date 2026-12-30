//go:build unix

package dxtun

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"net/netip"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"

	"github.com/UnboundTechCo/dxtun/split"
	"github.com/UnboundTechCo/dxtun/tunneltest"
)

// C2, E1, E3, I2: whatever server an app asks, the tunnel answers, from the
// resolver behind the proxy, over TCP and one connection.
func TestLookups(t *testing.T) {
	names := &tunneltest.Resolver{Addresses: map[string]netip.Addr{"a.example": netip.MustParseAddr("192.0.2.7")}}
	w := newWorld(t, nil)
	w.core.Internet = tunneltest.Everywhere{Names: names}
	for _, server := range []string{tunneltest.DNS.String(), tunneltest.DNS6.String(), "8.8.8.8:53"} {
		if got := first(w.resolve(t, server, "a.example.", dnsmessage.TypeA)); got != "192.0.2.7" {
			t.Errorf("%s: %q", server, got)
		}
		if answer := w.resolve(t, server, "a.example.", dnsmessage.TypeAAAA); answer.RCode != dnsmessage.RCodeSuccess || len(answer.Answers) > 0 {
			t.Errorf("%s: AAAA: %+v", server, answer)
		}
	}
	w.resolve(t, "8.8.8.8:53", "b.example.", dnsmessage.TypeA)
	if streams := w.core.Streams(); len(streams) != 1 || streams[0].String() != "1.1.1.1:53" || len(w.core.Packets()) > 0 {
		t.Errorf("the proxy was asked for %v over TCP and %v over UDP", streams, w.core.Packets())
	}
	w.watched.did(func() {
		if w.watched.asked != 2 || w.watched.answered != 2 || w.watched.connections > 0 {
			t.Errorf("counted %d lookups, %d answered, %d connections", w.watched.asked, w.watched.answered, w.watched.connections)
		}
	})
	if got := w.NamesOf(netip.MustParseAddr("192.0.2.7")); len(got) != 1 || got[0] != "a.example" { // E5
		t.Errorf("the address belongs to %v", got)
	}
	// E9: the leak test's lookup reaches the resolver each time.
	for range 2 {
		if err := w.LookUp(t.Context(), "a.example"); err != nil {
			t.Error(err)
		}
	}
	if asked := len(names.Asked()); asked != 4 {
		t.Errorf("the resolver was asked %d times: %v", asked, names.Asked())
	}
}

// RFC 7766: an app may ask over TCP, more than once on a connection.
func TestLookupsOverTCP(t *testing.T) {
	w := newWorld(t, nil)
	conn := w.dial(t, tunneltest.DNS.String())
	for _, name := range []string{"a.example.", "b.example."} {
		message := question(t, name, dnsmessage.TypeA)
		conn.Write(append(binary.BigEndian.AppendUint16(nil, uint16(len(message))), message...))
		size := make([]byte, 2)
		io.ReadFull(conn, size)
		answer := make([]byte, binary.BigEndian.Uint16(size))
		if _, err := io.ReadFull(conn, answer); err != nil {
			t.Fatal(err)
		}
		if got := first(unpack(t, answer)); got != tunneltest.DefaultAddress.String() {
			t.Errorf("%s: %q", name, got)
		}
	}
	if count := w.flows.count(); count != 1 {
		t.Errorf("%d connections are known", count)
	}
}

// C2: what is on port 53 and is no lookup goes on like everything else.
func TestPort53WithoutLookups(t *testing.T) {
	w := newWorld(t, nil)
	w.core.Internet = everyPort{}
	echo(t, w.dial(t, "192.0.2.1:53"), "SSH-2.0-OpenSSH_9.9 and more\r\n")
	echo(t, w.dial(t, "192.0.2.1:53"), "short")
	echo(t, w.talk(t, "192.0.2.1:53"), "not a lookup")
	if streams, packets := w.core.Streams(), w.core.Packets(); len(streams) != 2 || len(packets) != 1 {
		t.Errorf("%v over TCP, %v over UDP", streams, packets)
	}
}

// everyPort sends back what it gets, on every port.
type everyPort struct{ tunneltest.Everywhere }

func (everyPort) Stream(netip.AddrPort) func(context.Context, net.Conn) {
	return tunneltest.Everywhere{}.Stream(netip.MustParseAddrPort("192.0.2.1:7"))
}

func (everyPort) Packet(address netip.AddrPort, payload []byte, answer func(netip.AddrPort, []byte)) {
	answer(address, payload)
}

// E4, D5, I3: no proxy, and the app hears so at once. The log says why, but
// not for which name.
func TestLookupsWithoutAProxy(t *testing.T) {
	w := newWorld(t, nil)
	w.core.Close()
	started := time.Now()
	answer := w.resolve(t, tunneltest.DNS.String(), "a.example.", dnsmessage.TypeA)
	if took := time.Since(started); answer.RCode != dnsmessage.RCodeServerFailure || took > time.Second {
		t.Errorf("%v after %v", answer.RCode, took)
	}
	w.watched.did(func() {
		if w.watched.asked != 1 || w.watched.answered != 0 {
			t.Errorf("counted %d lookups, %d answered", w.watched.asked, w.watched.answered)
		}
	})
	if log := w.watched.log(); log != "a lookup got no answer: connection refused" {
		t.Errorf("logged %q", log)
	}
}

// E2, G1: an excluded name is asked from the network the device is on, and
// what is there is reached directly. Everything else stays in the tunnel.
func TestExcludedNames(t *testing.T) {
	server := netip.MustParseAddrPort(home(t))
	w := newWorld(t, func(c *Config) {
		c.Split = split.Split{Mode: split.Exclude, Names: []split.Names{listed{"direct.example": true}}}
		c.LookUp = func(context.Context, string) ([]netip.Addr, error) { return []netip.Addr{server.Addr()}, nil }
	})
	if got := first(w.resolve(t, "8.8.8.8:53", "direct.example.", dnsmessage.TypeA)); got != "127.0.0.1" {
		t.Errorf("found at %q", got)
	}
	echo(t, w.dial(t, server.String()), "hello")
	echo(t, w.talk(t, server.String()), "hello")
	if streams := w.core.Streams(); len(streams) > 0 || len(w.core.Packets()) > 0 {
		t.Errorf("the proxy saw %v and %v", streams, w.core.Packets())
	}
	if got := first(w.resolve(t, "8.8.8.8:53", "other.example.", dnsmessage.TypeA)); got != tunneltest.DefaultAddress.String() {
		t.Errorf("the other name was found at %q", got)
	}
}

// C1: the core's own programs go direct with everything, their lookups too,
// or they would run in circles.
func TestOwnPrograms(t *testing.T) {
	server := home(t)
	w := newWorld(t, func(c *Config) {
		c.Own = split.NewApps([]string{"/opt/vpn/core"}, false, func(string) bool { return false })
		c.Owner = func(_ string, _, destination netip.AddrPort) string {
			if destination.Port() == 7 {
				return "/usr/bin/other"
			}
			return "/opt/vpn/core"
		}
	})
	echo(t, w.dial(t, server), "hello")
	echo(t, w.talk(t, server), "hello")
	app := w.talk(t, "127.0.0.1:53")
	app.Write(question(t, "a.example.", dnsmessage.TypeA))
	time.Sleep(50 * time.Millisecond)
	if streams := w.core.Streams(); len(streams) > 0 {
		t.Errorf("the proxy was asked for %v", streams)
	}
	echo(t, w.dial(t, "192.0.2.1:7"), "hello")
	if len(w.core.Streams()) != 1 {
		t.Error("another program's connection did not go through the proxy")
	}
}
