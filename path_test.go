//go:build unix

package dxtun

import (
	"net"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/UnboundTechCo/dxtun/split"
	"github.com/UnboundTechCo/dxtun/tunneltest"
)

// G4: the name in a QUIC connection's first datagrams decides, and what is no
// QUIC does not wait for one.
func TestNameFromQUIC(t *testing.T) {
	server := home(t)
	w := newWorld(t, func(c *Config) {
		c.Split = split.Split{Mode: split.Only, Names: []split.Names{listed{"inside.example": true}}}
	})
	send := func(address, name string) net.Conn {
		app := w.talk(t, address)
		for _, datagram := range tunneltest.QUICHello(t, name) {
			app.Write(datagram)
		}
		return app
	}
	if size, err := send("192.0.2.1:443", "inside.example").Read(make([]byte, 1<<16)); err != nil || size < 1200 {
		t.Errorf("the listed name: %d bytes, %v", size, err)
	}
	if packets := w.core.Packets(); len(packets) != 1 {
		t.Errorf("the proxy got packets for %v", packets)
	}
	// The home server stands at an address that is not listed, so what goes
	// there without the name goes direct.
	if size, err := send(server, "outside.example").Read(make([]byte, 1<<16)); err != nil || size < 1200 {
		t.Errorf("another name: %d bytes, %v", size, err)
	}
	started := time.Now()
	echo(t, w.talk(t, server), "no QUIC")
	if took := time.Since(started); took > nameWithin/2 {
		t.Errorf("no QUIC took %v", took)
	}
	if packets := w.core.Packets(); len(packets) != 1 {
		t.Errorf("the proxy got packets for %v", packets)
	}
}

// A QUIC connection whose name stays open is not held up for long.
func TestHalfAName(t *testing.T) {
	w := newWorld(t, func(c *Config) {
		c.Split = split.Split{Mode: split.Exclude, Names: []split.Names{listed{"direct.example": true}}}
	})
	app := w.talk(t, "192.0.2.1:443")
	hello := tunneltest.QUICHello(t, strings.Repeat("long.", 40)+"example")
	if len(hello) < 2 {
		t.Skip("this client's first message fits into one datagram")
	}
	// Without the first one, the message has no beginning.
	started := time.Now()
	app.Write(hello[1])
	size, err := app.Read(make([]byte, 1<<16))
	if took := time.Since(started); err != nil || size != len(hello[1]) || took < nameWithin/2 || took > 2*nameWithin {
		t.Errorf("%d bytes after %v, %v", size, took, err)
	}
}

// Nor is it when more datagrams wait at that moment than there is room for.
func TestHalfANameInACrowd(t *testing.T) {
	w := newWorld(t, func(c *Config) {
		c.Split = split.Split{Mode: split.Exclude, Names: []split.Names{listed{"direct.example": true}}}
	})
	hello := tunneltest.QUICHello(t, strings.Repeat("long.", 40)+"example")
	if len(hello) < 2 {
		t.Skip("this client's first message fits into one datagram")
	}
	w.core.Delay(2 * nameWithin)
	app, err := w.phone.ListenUDP()
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	half, crowd := "192.0.2.1:443", "192.0.2.2:7"
	app.WriteTo(hello[1], net.UDPAddrFromAddrPort(netip.MustParseAddrPort(half)))
	for range 2 * early {
		app.WriteTo([]byte("hello"), net.UDPAddrFromAddrPort(netip.MustParseAddrPort(crowd)))
	}
	app.SetDeadline(time.Now().Add(soon))
	for buffer := make([]byte, 1<<16); ; {
		_, from, err := app.ReadFrom(buffer)
		if err != nil {
			t.Fatalf("the half name is still held: %v", err)
		}
		if from.String() == half {
			return
		}
	}
}
