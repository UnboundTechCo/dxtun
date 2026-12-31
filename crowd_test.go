//go:build unix

package dxtun

import (
	"context"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/UnboundTechCo/dxtun/device"
	"github.com/UnboundTechCo/dxtun/tunneltest"
)

// opening is a way for an app to open the connection with that number.
type opening func(context.Context, int) (net.Conn, error)

// hello opens a connection, if it can, and tells whether it got an answer.
func (open opening) hello(t *testing.T, number int) (conn net.Conn, answered bool) {
	ctx, cancel := context.WithTimeout(t.Context(), soon)
	defer cancel()
	conn, err := open(ctx, number)
	if err != nil {
		return nil, false
	}
	conn.SetDeadline(time.Now().Add(soon))
	defer conn.SetDeadline(time.Time{}) // its timers would go on after Close
	io.WriteString(conn, "hello")
	_, err = conn.Read(make([]byte, 100))
	return conn, err == nil
}

// J1: far more connections at once than there is room for. The latest work, the
// others are ended, and none is refused for the crowd.
func TestACrowd(t *testing.T) {
	w := newWorld(t, func(c *Config) { c.Small = true })
	for what, open := range map[string]opening{"TCP": w.phone.TCP, "UDP": w.phone.UDP} {
		most := map[string]int{"TCP": tight.connections, "UDP": tight.talks}[what]
		conns := make([]net.Conn, 3*most)
		var failed atomic.Int32
		inParallel(len(conns), 100, func(i int) {
			conn, answered := open.hello(t, i)
			if conns[i] = conn; !answered {
				failed.Add(1)
			}
		})
		if failed := int(failed.Load()); failed > most/20 {
			if strings.Contains(w.watched.log(), syscall.EADDRNOTAVAIL.Error()) {
				t.Skip("this computer has no ports left for a while, after many such tests")
			}
			t.Errorf("%s: %d of %d failed\n%s", what, failed, len(conns), w.watched.log())
		}
		if open := map[string]*opened{"TCP": w.flows, "UDP": w.talks.opened}[what].count(); open > most {
			t.Errorf("%s: %d are open", what, open)
		}
		for _, conn := range conns {
			if conn != nil {
				conn.Close()
			}
		}
	}
	echo(t, w.dial(t, "192.0.2.1:7"), "hello")
	echo(t, w.talk(t, "192.0.2.1:7"), "hello")
}

// D6: all at the same moment, as after a change of network. A system has only
// 128 wait at the proxy's port, and Apple's refuse one more.
func TestABurst(t *testing.T) {
	w := newWorld(t, nil)
	for what, open := range map[string]opening{"TCP": w.phone.TCP, "UDP": w.phone.UDP} {
		var failed atomic.Int32
		inParallel(500, 500, func(i int) {
			conn, answered := open.hello(t, i)
			if !answered {
				failed.Add(1)
			}
			if conn != nil {
				conn.Close()
			}
		})
		if failed := failed.Load(); failed > 0 {
			t.Errorf("%s: %d of 500 failed\n%s", what, failed, w.watched.log())
		}
	}
}

// inParallel does work for every number below count, some at once.
func inParallel(count, atOnce int, work func(number int)) {
	var next atomic.Int64
	var wait sync.WaitGroup
	for range atOnce {
		wait.Go(func() {
			for number := int(next.Add(1)) - 1; number < count; number = int(next.Add(1)) - 1 {
				work(number)
			}
		})
	}
	wait.Wait()
}

// The system may have no socket left. That refuses what is new and breaks
// nothing: all works again once there are some.
func TestNoSocketsLeft(t *testing.T) {
	w := newWorld(t, nil)
	before := w.dial(t, "192.0.2.1:7")
	echo(t, before, "hello")
	var limit syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_NOFILE, &limit); err != nil {
		t.Fatal(err)
	}
	files := openFiles()
	low := limit
	low.Cur = uint64(files) + 20
	if err := syscall.Setrlimit(syscall.RLIMIT_NOFILE, &low); err != nil {
		t.Skip(err)
	}
	restore := sync.OnceFunc(func() { syscall.Setrlimit(syscall.RLIMIT_NOFILE, &limit) })
	defer restore()
	var opened []net.Conn
	refused := 0
	for i := range 60 {
		ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
		if conn, err := w.phone.TCP(ctx, i); err != nil {
			refused++
		} else {
			opened = append(opened, conn)
		}
		cancel()
		if conn, err := w.phone.UDP(ctx, i); err == nil {
			io.WriteString(conn, "hello")
			opened = append(opened, conn)
		}
	}
	if refused == 0 {
		t.Error("there were sockets for all")
	}
	echo(t, before, "still here")
	for _, conn := range opened {
		conn.Close()
	}
	restore()
	w.Reset()
	echo(t, w.dial(t, "192.0.2.1:7"), "hello")
	echo(t, w.talk(t, "192.0.2.1:7"), "hello")
}

// B5, H3: Close ends everything at once, whatever is under way.
func TestCloseInTheMiddle(t *testing.T) {
	w := newWorld(t, func(c *Config) { c.Small = true })
	w.core.Delay(5 * time.Millisecond)
	ctx, cancel := context.WithCancel(t.Context())
	var wait sync.WaitGroup
	defer wait.Wait()
	defer cancel()
	for i := range 30 {
		wait.Go(func() {
			for ctx.Err() == nil {
				open := []func(context.Context, int) (net.Conn, error){w.phone.TCP, w.phone.UDP}[rand.IntN(2)]
				short, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
				if conn, err := open(short, i); err == nil {
					conn.SetDeadline(time.Now().Add(100 * time.Millisecond))
					io.WriteString(conn, "hello")
					conn.Read(make([]byte, 100))
					conn.Close()
				}
				cancel()
				w.phone.Knock(uint16(1000+rand.IntN(9000)), fmt.Sprintf("192.0.2.%d:7", i))
			}
		})
	}
	for range 40 {
		time.Sleep(rand.N(40 * time.Millisecond))
		started := time.Now()
		w.Close()
		if took := time.Since(started); took > time.Second || w.Err() != nil {
			t.Fatalf("Close took %v, ended with %v", took, w.Err())
		}
		borrowed, err := device.Borrow(w.phone.Descriptor)
		if err != nil {
			t.Fatal(err)
		}
		config := w.config
		config.Device = borrowed
		tunneltest.FewWorkers(func() { w.Tunnel, err = Start(config) })
		if err != nil {
			t.Fatal(err)
		}
	}
}
