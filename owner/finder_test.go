//go:build windows || (linux && !android)

package owner

import (
	"net"
	"net/netip"
	"os"
	"testing"
)

// isThis tells whether path is that of this program, however it is written.
func isThis(path string) bool {
	own, err := os.Executable()
	if err != nil {
		return false
	}
	this, err := os.Stat(own)
	if err != nil {
		return false
	}
	other, err := os.Stat(path)
	return err == nil && os.SameFile(this, other)
}

// K1, K2: the program of a socket is found, however it was opened.
func TestFind(t *testing.T) {
	server, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	tcp, err := net.Dial("tcp4", server.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer tcp.Close()

	finder := New()
	port := func(address net.Addr) netip.AddrPort { return netip.MustParseAddrPort(address.String()) }
	if got := finder.Find("tcp", port(tcp.LocalAddr()), port(tcp.RemoteAddr())); !isThis(got) {
		t.Errorf("the owner of a TCP connection is %q", got)
	}
	anyone := netip.MustParseAddrPort("127.0.0.1:9")
	for _, network := range []string{"udp4", "udp"} { // the second is for IPv6 too
		conn, err := net.ListenUDP(network, nil)
		if err != nil {
			t.Fatal(err)
		}
		source := netip.AddrPortFrom(anyone.Addr(), port(conn.LocalAddr()).Port())
		if got := finder.Find("udp", source, anyone); !isThis(got) {
			t.Errorf("the owner of a %s socket is %q", network, got)
		}
		conn.Close()
		if got := finder.Find("udp", source, anyone); got != "" {
			t.Errorf("a closed %s socket belongs to %q", network, got)
		}
	}
	for _, found := range Connections(isThis) {
		if found.Destination.Addr().IsLoopback() {
			t.Errorf("a connection inside this computer: %v", found)
		}
	}
}

// Every new connection is looked up, so it has to be quick.
func BenchmarkFind(b *testing.B) {
	conn, err := net.ListenUDP("udp4", nil)
	if err != nil {
		b.Fatal(err)
	}
	defer conn.Close()
	anyone := netip.MustParseAddrPort("127.0.0.1:9")
	source := netip.AddrPortFrom(anyone.Addr(), netip.MustParseAddrPort(conn.LocalAddr().String()).Port())
	finder := New()
	for b.Loop() {
		if finder.Find("udp", source, anyone) == "" {
			b.Fatal("not found")
		}
	}
}
