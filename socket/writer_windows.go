package socket

import (
	"errors"
	"net"
	"syscall"
)

// Writer sends datagrams on a socket that knows where they go. Any number of
// goroutines may use it.
type Writer struct{ conn net.Conn }

// NewWriter sends on conn.
func NewWriter(conn syscall.Conn) (*Writer, error) {
	plain, ok := conn.(net.Conn)
	if !ok {
		return nil, errors.New("not a connection")
	}
	return &Writer{conn: plain}, nil
}

// Send sends a datagram. Windows takes it at once.
func (w *Writer) Send(datagram []byte) error {
	_, err := w.conn.Write(datagram)
	return err
}
