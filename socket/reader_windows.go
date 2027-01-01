package socket

import (
	"errors"
	"io"
	"net"
	"net/netip"
	"syscall"

	"golang.org/x/sys/windows"
)

// Reader reads from one socket. Only one goroutine may use it at a time. On
// Windows it holds its buffer while it waits: a desktop has the memory, and
// Windows has no plain way to ask a socket first.
type Reader struct {
	conn    net.Conn
	buffers *Buffers
	offset  int
}

// NewReader reads from conn into buffers, from offset on.
func NewReader(conn syscall.Conn, buffers *Buffers, offset int) (*Reader, error) {
	plain, ok := conn.(net.Conn)
	if !ok {
		return nil, errors.New("not a connection")
	}
	if datagrams, ok := conn.(*net.UDPConn); ok {
		if err := ready(datagrams); err != nil {
			return nil, err
		}
	}
	return &Reader{conn: plain, buffers: buffers, offset: offset}, nil
}

// Offset is where in a buffer what arrived begins.
func (r *Reader) Offset() int { return r.offset }

// Next waits for what arrives next: some bytes on a TCP connection, where a
// size of 0 is the end, or one datagram. The caller returns the buffer.
func (r *Reader) Next() (buffer *[]byte, size int, err error) {
	buffer = r.buffers.Take()
	size, err = r.conn.Read((*buffer)[r.offset:])
	if err != nil && !(size == 0 && errors.Is(err, io.EOF)) {
		r.buffers.Return(buffer)
		return nil, 0, err
	}
	return buffer, size, nil
}

// NextFrom is Next for a UDP socket that hears from anyone.
func (r *Reader) NextFrom() (buffer *[]byte, size int, from netip.AddrPort, err error) {
	conn, ok := r.conn.(*net.UDPConn)
	if !ok {
		return nil, 0, from, errors.New("not a UDP socket")
	}
	buffer = r.buffers.Take()
	for {
		size, from, err = conn.ReadFromUDPAddrPort((*buffer)[r.offset:])
		// Windows tells here that nobody took an earlier datagram. The socket
		// works on, for everyone else.
		if !errors.Is(err, windows.WSAECONNRESET) {
			break
		}
	}
	if err != nil {
		r.buffers.Return(buffer)
		return nil, 0, from, err
	}
	return buffer, size, netip.AddrPortFrom(from.Addr().Unmap(), from.Port()), nil
}
