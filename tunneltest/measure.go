package tunneltest

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Download is how fast the apps get data over conns connections at once, in
// Mbit/s.
func (p *Phone) Download(t testing.TB, conns int, during time.Duration) float64 {
	return p.transfer(t, PortSource, conns, during, net.Conn.Read)
}

// Paced is Download at the pace of a mobile network, about 25 Mbit/s for each
// connection.
func (p *Phone) Paced(t testing.TB, conns int, during time.Duration) float64 {
	return p.transfer(t, PortPaced, conns, during, net.Conn.Read)
}

// Upload is how fast they send.
func (p *Phone) Upload(t testing.TB, conns int, during time.Duration) float64 {
	return p.transfer(t, PortDiscard, conns, during, net.Conn.Write)
}

func (p *Phone) transfer(t testing.TB, port, conns int, during time.Duration, move func(net.Conn, []byte) (int, error)) float64 {
	t.Helper()
	var total atomic.Int64
	var wait sync.WaitGroup
	for i := range conns {
		conn, err := p.Dial(t.Context(), fmt.Sprintf("93.184.216.%d:%d", i+1, port))
		if err != nil {
			t.Fatal(err)
		}
		conn.SetDeadline(time.Now().Add(during))
		wait.Go(func() {
			defer conn.Close()
			buffer := make([]byte, 128<<10)
			for {
				size, err := move(conn, buffer)
				total.Add(int64(size))
				if err != nil {
					return
				}
			}
		})
	}
	wait.Wait()
	return float64(total.Load()) * 8 / during.Seconds() / 1e6
}

// Idle is what count idle connections cost, with the apps and the core of the
// test: bytes and goroutines.
func (p *Phone) Idle(t testing.TB, count int, open func(context.Context, int) (net.Conn, error)) (bytes int64, goroutines int) {
	t.Helper()
	before, running := Memory(), runtime.NumGoroutine()
	conns := make([]net.Conn, count)
	for i := range conns {
		conn, err := open(t.Context(), i)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(5 * time.Second))
		conn.Write([]byte("hello"))
		if _, err := conn.Read(make([]byte, 100)); err != nil {
			t.Fatal(err)
		}
		conns[i] = conn
	}
	return Memory() - before, runtime.NumGoroutine() - running
}

// TCP and UDP open connections for Idle, each to another address.
func (p *Phone) TCP(ctx context.Context, number int) (net.Conn, error) {
	return p.Dial(ctx, fmt.Sprintf("%v:80", someone(number)))
}

func (p *Phone) UDP(_ context.Context, number int) (net.Conn, error) {
	return p.DialUDP(fmt.Sprintf("%v:443", someone(number)))
}

func someone(number int) netip.Addr {
	return netip.AddrFrom4([4]byte{93, 184, byte(number >> 8), byte(number)})
}

// Memory is how much the process takes for itself.
func Memory() int64 {
	stats := collected()
	return int64(stats.HeapInuse + stats.StackInuse)
}

// Live is how much of that is in use. The rest Go keeps for later, such as the
// stacks of goroutines that ended.
func Live() int64 { return int64(collected().HeapAlloc) }

func collected() (stats runtime.MemStats) {
	runtime.GC()
	runtime.GC()
	time.Sleep(50 * time.Millisecond)
	runtime.ReadMemStats(&stats)
	return stats
}
