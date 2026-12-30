package proxy

import (
	"io"
	"net"
	"net/netip"
	"slices"
	"testing"
	"time"

	"github.com/UnboundTechCo/dxtun/socket"
)

// naming is a proxy that names these ports as relays, one after the other. It
// tells on over which of its associations ended.
func naming(t *testing.T, ports ...uint16) (proxy *Proxy, over <-chan uint16) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	ended := make(chan uint16, len(ports))
	go func() {
		for _, port := range ports {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				io.ReadFull(conn, make([]byte, 3))
				conn.Write([]byte{version, noPassword})
				io.ReadFull(conn, make([]byte, 10))
				conn.Write(appendAddress([]byte{version, succeeded, 0}, netip.AddrPortFrom(netip.IPv4Unspecified(), port)))
				io.Copy(io.Discard, conn)
				ended <- port
			}()
		}
	}()
	return &Proxy{Address: listener.Addr().(*net.TCPAddr).AddrPort()}, ended
}

func relayOf(t *testing.T, proxy *Proxy) (*Association, uint16) {
	association, err := proxy.Associate(soon(t), socket.NewBuffers(2000), 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(association.Close)
	return association, association.relay.RemoteAddr().(*net.UDPAddr).AddrPort().Port()
}

// D4: no two associations have the same relay, or their datagrams get mixed up.
func TestARelayThatIsTaken(t *testing.T) {
	proxy, over := naming(t, 7001, 7001, 7002, 7001)
	first, relay := relayOf(t, proxy)
	if relay != 7001 {
		t.Errorf("the first got %d", relay)
	}
	if _, relay := relayOf(t, proxy); relay != 7002 {
		t.Errorf("the second got %d, which the first has", relay)
	}
	ends := func(what string) {
		select {
		case port := <-over:
			if port != 7001 {
				t.Errorf("%s: %d ended", what, port)
			}
		case <-time.After(time.Second):
			t.Errorf("%s: still open", what)
		}
	}
	ends("the one with a relay that was taken")
	first.Close()
	first.Close()
	ends("the first")
	if _, relay := relayOf(t, proxy); relay != 7001 {
		t.Errorf("the third got %d, though 7001 is free again", relay)
	}
	if len(proxy.relays.open) != 2 {
		t.Errorf("two are open, noted are %v", proxy.relays.open)
	}
}

// A proxy may have one relay for everyone and tell them apart by where they
// come from.
func TestOneRelayForAll(t *testing.T) {
	proxy, _ := naming(t, slices.Repeat([]uint16{7003}, 1+2*asks)...)
	var open []*Association
	for range 3 {
		association, relay := relayOf(t, proxy)
		if relay != 7003 {
			t.Errorf("got %d", relay)
		}
		open = append(open, association)
	}
	for _, association := range open {
		association.Close()
	}
	if len(proxy.relays.open) != 0 {
		t.Errorf("none is open, noted are %v", proxy.relays.open)
	}
}
