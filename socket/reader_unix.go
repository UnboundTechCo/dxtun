//go:build unix

package socket

import (
	"net/netip"
	"syscall"

	"golang.org/x/sys/unix"
)

// Reader reads from one socket. Only one goroutine may use it at a time.
type Reader struct {
	raw     syscall.RawConn
	attempt func(descriptor uintptr) (done bool)
	buffers *Buffers
	offset  int

	named  bool
	buffer *[]byte
	size   int
	from   unix.Sockaddr
	err    error
}

// NewReader reads from conn into buffers, from offset on.
func NewReader(conn syscall.Conn, buffers *Buffers, offset int) (*Reader, error) {
	raw, err := conn.SyscallConn()
	r := &Reader{raw: raw, buffers: buffers, offset: offset}
	r.attempt = r.try
	return r, err
}

// Offset is where in a buffer what arrived begins.
func (r *Reader) Offset() int { return r.offset }

// Next waits for what arrives next: some bytes on a TCP connection, where a
// size of 0 is the end, or one datagram. The caller returns the buffer.
func (r *Reader) Next() (buffer *[]byte, size int, err error) {
	r.named = false
	return r.next()
}

// NextFrom is Next for a UDP socket that hears from anyone.
func (r *Reader) NextFrom() (buffer *[]byte, size int, from netip.AddrPort, err error) {
	r.named = true
	buffer, size, err = r.next()
	return buffer, size, addressOf(r.from), err
}

func (r *Reader) next() (*[]byte, int, error) {
	r.err = nil
	if err := r.raw.Read(r.attempt); err != nil {
		return nil, 0, err
	}
	if r.err != nil {
		return nil, 0, r.err
	}
	return r.buffer, r.size, nil
}

// try reads if there is something, and otherwise asks to be called again.
func (r *Reader) try(descriptor uintptr) (done bool) {
	r.buffer = r.buffers.Take()
	for {
		if r.named {
			r.size, r.from, r.err = unix.Recvfrom(int(descriptor), (*r.buffer)[r.offset:], 0)
		} else {
			r.size, r.err = unix.Read(int(descriptor), (*r.buffer)[r.offset:])
		}
		if r.err != unix.EINTR {
			break
		}
	}
	if r.err != nil {
		r.buffers.Return(r.buffer)
		r.buffer = nil
	}
	return r.err != unix.EAGAIN
}

func addressOf(address unix.Sockaddr) netip.AddrPort {
	switch address := address.(type) {
	case *unix.SockaddrInet4:
		return netip.AddrPortFrom(netip.AddrFrom4(address.Addr), uint16(address.Port))
	case *unix.SockaddrInet6:
		return netip.AddrPortFrom(netip.AddrFrom16(address.Addr).Unmap(), uint16(address.Port))
	}
	return netip.AddrPort{}
}
