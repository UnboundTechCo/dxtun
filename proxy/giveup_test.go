package proxy

import (
	"context"
	"errors"
	"io"
	"net"
	"sync"
	"syscall"
	"testing"

	"github.com/UnboundTechCo/dxtun/tunneltest"
)

// A request may be given up at the very moment it fails: neither then nor later
// does anything touch what is gone.
func TestGivenUpWhileItFails(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	proxy := &Proxy{Address: listener.Addr().(*net.TCPAddr).AddrPort()}
	times := 1000
	if tunneltest.Racing {
		times = 300
	}
	for range times {
		ctx, giveUp := context.WithCancel(t.Context())
		var wait sync.WaitGroup
		wait.Go(func() {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			io.ReadFull(conn, make([]byte, 3))
			io.WriteString(conn, "no")
			giveUp()
			conn.Close()
		})
		// Others keep the processors busy, so what was started runs late.
		for range 20 {
			wait.Go(func() { <-ctx.Done() })
		}
		if conn, err := proxy.Connect(ctx, address("93.184.216.34:80")); err == nil {
			conn.Close()
			t.Fatal("connected to nothing")
		} else if errors.Is(err, syscall.EADDRNOTAVAIL) {
			t.Skip("this computer has no ports left for a while, after many other tests")
		}
		wait.Wait()
	}
}
