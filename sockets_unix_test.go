//go:build unix

package dxtun

import (
	"context"
	"io"
	"net"
	"sync"
	"syscall"
	"testing"
	"time"
)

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
