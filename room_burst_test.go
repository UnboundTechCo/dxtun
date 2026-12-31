//go:build unix

package dxtun

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/netip"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/UnboundTechCo/dxtun/tunneltest"
)

// distant is an internet that takes a moment to answer.
type distant struct{ tunneltest.Everywhere }

const away = 200 * time.Millisecond

func (d distant) Stream(address netip.AddrPort) func(context.Context, net.Conn) {
	serve := d.Everywhere.Stream(address)
	return func(ctx context.Context, conn net.Conn) {
		time.Sleep(away)
		serve(ctx, conn)
	}
}

func (d distant) Packet(address netip.AddrPort, payload []byte, answer func(netip.AddrPort, []byte)) {
	payload = bytes.Clone(payload)
	time.AfterFunc(away, func() { d.Everywhere.Packet(address, payload, answer) })
}

// crowded is an internet that lets in only a few at once: who comes in its first
// second has the answer late.
type crowded struct {
	tunneltest.Everywhere
	opened time.Time
}

func (c crowded) Stream(address netip.AddrPort) func(context.Context, net.Conn) {
	serve := c.Everywhere.Stream(address)
	return func(ctx context.Context, conn net.Conn) {
		if time.Since(c.opened) < time.Second {
			time.Sleep(finished + patience/2)
		}
		serve(ctx, conn)
	}
}

// J2: a server that so many ask at once answers late. Until then none of them
// ends for those that wait for memory, and these get in after that.
func TestALateAnswerIsWaitedFor(t *testing.T) {
	const count = 2 * few
	w := full(t, crowded{opened: time.Now()})
	var failed atomic.Int32
	inParallel(count, count, func(int) {
		conn, err := w.phone.Dial(t.Context(), someone)
		if err != nil {
			failed.Add(1)
			return
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(finished + patience + soon))
		io.WriteString(conn, "hello")
		if _, err := conn.Read(make([]byte, 100)); err != nil {
			failed.Add(1)
		}
	})
	if failed := failed.Load(); failed > 0 {
		t.Errorf("%d of %d failed\n%s", failed, count, w.watched.log())
	}
}

// limited is a world whose core takes forEach bytes for every connection. left
// is what is left then. Half of the time until the answer comes it takes them,
// and as long after its end it still holds them.
func limited(t *testing.T, left func(taken int64) int64) *world {
	var taken atomic.Int64
	w := newWorld(t, func(c *Config) {
		c.Small, c.Left = true, func() int64 { return left(taken.Load()) }
	}, distant{})
	const look, late = 10 * time.Millisecond, int(away / 2 / (10 * time.Millisecond))
	done, ended := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(ended)
		open := make([]int64, 3*late) // every look
		for {
			select {
			case <-done:
				return
			case <-time.After(look):
			}
			open = append(open[1:], int64(w.core.Connections()))
			taken.Store(forEach * slices.Max(open[late:2*late]))
			left(taken.Load())
		}
	}()
	t.Cleanup(func() { close(done); <-ended })
	return w
}

const forEach = 140 << 10

// J2: far more connections begin at the same moment than there is memory for.
// They wait for their turn, and all of them work.
func TestABurstWaitsForMemory(t *testing.T) {
	const all, count = 30 << 20, 400
	var most atomic.Int64
	w := limited(t, func(taken int64) int64 {
		most.Store(max(most.Load(), taken))
		return all - taken
	})
	var failed atomic.Int32
	inParallel(count, count, func(i int) {
		open := w.phone.TCP
		if i%4 == 3 {
			open = w.phone.UDP
		}
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		conn, err := open(ctx, i)
		if err != nil {
			failed.Add(1)
			return
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(10 * time.Second))
		io.WriteString(conn, "hello")
		if _, err := conn.Read(make([]byte, 100)); err != nil {
			failed.Add(1)
		}
	})
	time.Sleep(away) // what the last ones take
	if took := most.Load(); took > all {
		t.Errorf("took %d MB of %d", took>>20, all>>20)
	}
	if failed := failed.Load(); failed > 0 {
		t.Errorf("%d of %d failed\n%s", failed, count, w.watched.log())
	}
}
