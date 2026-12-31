//go:build unix

package dxtun

import (
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/UnboundTechCo/dxtun/device"
	"github.com/UnboundTechCo/dxtun/tunneltest"
)

const soon = 3 * time.Second

// world is a tunnel between the apps of a phone and a core.
type world struct {
	*Tunnel
	phone   *tunneltest.Phone
	core    *tunneltest.Core
	watched *watched
}

// newWorld starts a tunnel like a VPN app does, with a proxy that has everything
// behind it, or behind if that is given. When the test ends, nothing of it may be
// left.
func newWorld(t testing.TB, change func(*Config), behind ...tunneltest.Internet) *world {
	t.Helper()
	return newWorldOf(t, 4064, change, behind...)
}

func newWorldOf(t testing.TB, mtu int, change func(*Config), behind ...tunneltest.Internet) *world {
	t.Helper()
	before := runtime.NumGoroutine()
	w := &world{core: tunneltest.NewCore(t), watched: &watched{}}
	w.core.SharePorts()
	for _, internet := range behind {
		w.core.Internet = internet
	}
	tunneltest.FewWorkers(func() { w.phone = tunneltest.NewPhone(t, mtu) })
	outside := runtime.NumGoroutine() - before
	borrowed, err := device.Borrow(w.phone.Descriptor)
	if err != nil {
		t.Fatal(err)
	}
	config := Config{
		Device: borrowed, MTU: mtu,
		Proxy:    netip.AddrPortFrom(netip.AddrFrom4([4]byte{127, 0, 0, 1}), uint16(w.core.Port())),
		Resolver: netip.MustParseAddrPort("1.1.1.1:53"),
		DNS:      []netip.Addr{tunneltest.DNS.Addr(), tunneltest.DNS6.Addr()},
		Watcher:  w.watched,
		Log:      func(message string) { w.watched.note(message) },
		Crashed:  func(cause any, stack []byte) { t.Errorf("crashed: %v\n%s", cause, stack) },
	}
	if change != nil {
		change(&config)
	}
	tunneltest.FewWorkers(func() { w.Tunnel, err = Start(config) })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		started := time.Now()
		w.Close()
		if took := time.Since(started); took > time.Second {
			t.Errorf("Close took %v", took)
		}
		if m := w.memory; m != nil && w.Err() == nil && !tunneltest.Within(soon, func() bool { return m.places() == [3]int{} }) {
			t.Errorf("%v wait, are inside and are opening after the end", m.places())
		}
		if t.Failed() {
			return
		}
		w.core.CutConnections()
		if !tunneltest.Within(soon, func() bool { return runtime.NumGoroutine() <= before+outside+2 }) {
			t.Errorf("%d goroutines, %d before\n%s", runtime.NumGoroutine(), before+outside, stacks())
		}
	})
	return w
}

// places are how many connections wait for memory, have it, and had no answer yet.
func (r *room) places() [3]int {
	r.access.Lock()
	defer r.access.Unlock()
	return [3]int{len(r.line), int(r.inside.Load()), int(r.opening.Load())}
}

// stacks is where every goroutine is.
func stacks() []byte {
	all := make([]byte, 1<<20)
	return all[:runtime.Stack(all, true)]
}

// dial connects an app, or fails the test.
func (w *world) dial(t testing.TB, address string) net.Conn {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), soon)
	defer cancel()
	conn, err := w.phone.Dial(ctx, address)
	if err != nil {
		t.Fatalf("%s: %v", address, err)
	}
	conn.SetDeadline(time.Now().Add(soon))
	t.Cleanup(func() { conn.Close() })
	return conn
}

// refused checks that an app's connection to address is refused at once.
func (w *world) refused(t *testing.T, address string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), soon)
	defer cancel()
	started := time.Now()
	conn, err := w.phone.Dial(ctx, address)
	if err == nil {
		conn.Close()
		t.Errorf("%s: connected", address)
	} else if took := time.Since(started); took > time.Second || !strings.Contains(err.Error(), "refused") {
		t.Errorf("%s: %v after %v", address, err, took)
	}
}

// echo sends text over conn and expects it back.
func echo(t testing.TB, conn net.Conn, text string) {
	t.Helper()
	conn.SetDeadline(time.Now().Add(soon))
	if _, err := io.WriteString(conn, text); err != nil {
		t.Fatal(err)
	}
	back := make([]byte, len(text))
	if _, err := io.ReadFull(conn, back); err != nil || string(back) != text {
		t.Fatalf("got %q, %v", back, err)
	}
}

// talk opens a UDP socket of an app that talks to address.
func (w *world) talk(t testing.TB, address string) net.Conn {
	t.Helper()
	conn, err := w.phone.DialUDP(address)
	if err != nil {
		t.Fatal(err)
	}
	conn.SetDeadline(time.Now().Add(soon))
	t.Cleanup(func() { conn.Close() })
	return conn
}

// home is a server on the network the device is on: it sends back what it gets
// over TCP and UDP.
func home(t testing.TB) string {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	address := listener.Addr().String()
	packets, err := net.ListenPacket("udp4", address)
	if errors.Is(err, syscall.EADDRINUSE) {
		return home(t) // another program has this port for UDP
	} else if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { packets.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() { defer conn.Close(); io.Copy(conn, conn) }()
		}
	}()
	go func() {
		buffer := make([]byte, 1<<16)
		for {
			size, from, err := packets.ReadFrom(buffer)
			if err != nil {
				return
			}
			packets.WriteTo(buffer[:size], from)
		}
	}()
	return address
}
