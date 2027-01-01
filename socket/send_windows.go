package socket

import (
	"errors"
	"net"
	"net/netip"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Send sends a datagram, or loses it when that fails, as the network does. It
// never waits: while the network card is busy, which Go would wait for, it
// answers false, and the datagram was not sent. NewReader makes the socket ready
// for that.
func Send(conn *net.UDPConn, destination netip.AddrPort, payload []byte) (taken bool) {
	raw, err := conn.SyscallConn()
	if err != nil {
		return true
	}
	var to windows.Sockaddr
	if address := destination.Addr(); address.Is4() {
		to = &windows.SockaddrInet4{Port: int(destination.Port()), Addr: address.As4()}
	} else {
		to = &windows.SockaddrInet6{Port: int(destination.Port()), Addr: address.As16()}
	}
	raw.Control(func(descriptor uintptr) {
		err = windows.Sendto(windows.Handle(descriptor), payload, 0, to)
	})
	return !errors.Is(err, windows.WSAEWOULDBLOCK)
}

// burst is how many bytes of datagrams may wait at a socket until we take them.
// Windows would have 64 KB wait and lose the rest. A frame of a game that is
// streamed is larger, and all of it comes at once.
const burst = 1 << 20

// nonBlocking is FIONBIO: what would wait fails instead. It doesn't concern what
// Go does with the socket, which is overlapped.
const nonBlocking = 0x8004667e

// ready makes conn ready for bursts, and for Send.
func ready(conn *net.UDPConn) error {
	if err := conn.SetReadBuffer(burst); err != nil {
		return err
	}
	raw, err := conn.SyscallConn()
	if err != nil {
		return err
	}
	var failed error
	err = raw.Control(func(descriptor uintptr) {
		on, size := uint32(1), uint32(0)
		failed = windows.WSAIoctl(windows.Handle(descriptor), nonBlocking, (*byte)(unsafe.Pointer(&on)), uint32(unsafe.Sizeof(on)), nil, 0, &size, nil, 0)
	})
	return errors.Join(err, failed)
}
