//go:build unix

package socket

import (
	"sync"
	"syscall"

	"golang.org/x/sys/unix"
)

// Writer sends datagrams on a socket that knows where they go. Any number of
// goroutines may use it.
type Writer struct {
	raw     syscall.RawConn
	attempt func(descriptor uintptr) (done bool)

	access   sync.Mutex
	datagram []byte
	err      error
}

// NewWriter sends on conn.
func NewWriter(conn syscall.Conn) (*Writer, error) {
	raw, err := conn.SyscallConn()
	w := &Writer{raw: raw}
	w.attempt = w.try
	return w, err
}

// Send sends a datagram, or loses it when the socket can't take it now, as the
// function Send does.
func (w *Writer) Send(datagram []byte) error {
	w.access.Lock()
	defer w.access.Unlock()
	w.datagram = datagram
	if err := w.raw.Write(w.attempt); err != nil {
		return err
	}
	return w.err
}

// try never asks to be called again, which would be waiting.
func (w *Writer) try(descriptor uintptr) (done bool) {
	for {
		_, w.err = unix.Write(int(descriptor), w.datagram)
		if w.err != unix.EINTR {
			break
		}
	}
	if w.err == unix.EAGAIN || w.err == unix.ENOBUFS {
		w.err = nil // lost
	}
	return true
}
