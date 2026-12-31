package proxy

import (
	"net"
	"syscall"
	"testing"
	"time"
)

// D8: a knock that the system drops, since too many wait to be taken, gets in
// soon after there is room.
func TestAKnockComesAgain(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	fill(t, listener.(*net.TCPListener))

	proxy := &Proxy{Address: listener.Addr().(*net.TCPAddr).AddrPort()}
	entered := make(chan error, 1)
	go func() {
		conn, err := proxy.knock(t.Context())
		if err == nil {
			conn.Close()
		}
		entered <- err
	}()
	select {
	case err := <-entered:
		t.Fatalf("entered where there is no room, %v", err)
	case <-time.After(3 * again):
	}
	taken, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()
	select {
	case err := <-entered:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(4 * again): // the system asks again after a second
		t.Error("there is room, and it doesn't come")
	}
}

// fill has so many wait at the listener that the system drops the next one.
func fill(t *testing.T, listener *net.TCPListener) {
	t.Helper()
	raw, err := listener.SyscallConn()
	if err != nil {
		t.Fatal(err)
	}
	raw.Control(func(descriptor uintptr) { err = syscall.Listen(int(descriptor), 1) })
	if err != nil {
		t.Fatal(err)
	}
	dialer := net.Dialer{Timeout: 2 * again}
	// A phone may drop one because there were too many just now. Not two.
	for tries, dropped := 0, 0; dropped < 2; tries++ {
		if tries == 10 {
			t.Skip("this system lets in more than it was told")
		}
		conn, err := dialer.Dial("tcp", listener.Addr().String())
		if err != nil {
			dropped++
			continue
		}
		dropped = 0
		t.Cleanup(func() { conn.Close() })
	}
}
