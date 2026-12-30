//go:build windows || (linux && !android)

package system

import (
	"context"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/UnboundTechCo/dxtun/tunneltest"
)

const (
	loadTime = time.Second
	// slowest is what a tunnel has to carry even on a small computer that
	// runs the app and the proxy of the test too, in Mbit/s.
	slowest = 500
)

// load moves bytes to or from address over count connections at once, for
// loadTime, and gives the speed in Mbit/s.
func load(ctx context.Context, address, count string, move func(net.Conn, []byte) (int, error)) string {
	conns, _ := strconv.Atoi(count)
	var moved atomic.Int64
	var wait sync.WaitGroup
	for range conns {
		conn, err := new(net.Dialer).DialContext(ctx, "tcp", address)
		if err != nil {
			return reason(err)
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(loadTime))
		wait.Go(func() {
			buffer := make([]byte, 128<<10)
			for {
				size, err := move(conn, buffer)
				moved.Add(int64(size))
				if err != nil {
					return
				}
			}
		})
	}
	wait.Wait()
	return strconv.FormatInt(moved.Load()*8/1e6, 10)
}

// checkSpeed is a test of how fast a program gets and sends data through the
// tunnel, on its real interface with its large packets.
func checkSpeed(t *testing.T, program, somewhere string) {
	t.Helper()
	for _, way := range []struct {
		do   string
		port int
	}{{"take", tunneltest.PortSource}, {"give", tunneltest.PortDiscard}} {
		for _, conns := range []string{"1", "8"} {
			address := net.JoinHostPort(somewhere, strconv.Itoa(way.port))
			got := App(t, program, way.do+" "+address+" "+conns)
			if speed, err := strconv.Atoi(got); err != nil || speed < slowest {
				t.Errorf("%s over %s connections: %s Mbit/s, want %d", way.do, conns, got, slowest)
			}
		}
	}
}
