package direct

import (
	"bytes"
	"context"
	"encoding/binary"
	"net"
	"net/netip"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// CanPing tells whether Ping works on this system.
const CanPing = true

const (
	// longestPing is less than a stop may take: a ping can't be called back.
	longestPing = 4 * time.Second

	// What Windows wants room for beside the data: its own header, an ICMP
	// error and a status block (IcmpSendEcho2Ex, Icmp6SendEcho2).
	replyRoom = 40 + 8 + 16
	// Where in the reply the status is, 0 being success: in ICMP_ECHO_REPLY
	// and ICMPV6_ECHO_REPLY.
	statusAt   = 4
	statusAtV6 = 28
)

var (
	icmpLibrary = windows.NewLazySystemDLL("iphlpapi.dll")
	icmpOpen    = icmpLibrary.NewProc("IcmpCreateFile")
	icmpOpenV6  = icmpLibrary.NewProc("Icmp6CreateFile")
	icmpEcho    = icmpLibrary.NewProc("IcmpSendEcho2Ex")
	icmpEchoV6  = icmpLibrary.NewProc("Icmp6SendEcho2")
	icmpClose   = icmpLibrary.NewProc("IcmpCloseHandle")
)

// Ping sends message, an echo request (RFC 792, RFC 4443), to destination and
// gives the reply. Windows puts its own header before the data, so the reply
// is made of what was asked.
func (d Direct) Ping(ctx context.Context, destination netip.Addr, message []byte) ([]byte, error) {
	source, err := d.sourceTo(ctx, destination)
	if err != nil {
		return nil, err
	}
	open, statusAt := icmpOpen, statusAt
	if destination.Is6() {
		open, statusAt = icmpOpenV6, statusAtV6
	}
	handle, _, err := open.Call()
	if windows.Handle(handle) == windows.InvalidHandle {
		return nil, err
	}
	defer icmpClose.Call(handle)
	wait := longestPing
	if deadline, ok := ctx.Deadline(); ok {
		wait = max(min(wait, time.Until(deadline)), time.Millisecond)
	}
	reply := make([]byte, replyRoom+len(message))
	if err := echo(handle, source, destination, message[echoHeader:], reply, uint32(wait.Milliseconds())); err != nil {
		return nil, err
	}
	if status := binary.NativeEndian.Uint32(reply[statusAt:]); status != 0 {
		return nil, windows.Errno(status)
	}
	answer := bytes.Clone(message)
	answer[0] = echoReply
	if destination.Is6() {
		answer[0] = echoReplyV6
	}
	return answer, nil
}

func echo(handle uintptr, source, destination netip.Addr, data, reply []byte, wait uint32) error {
	// Never nil, also for a ping without data.
	first := unsafe.SliceData(append(data[:len(data):len(data)], 0))
	var count uintptr
	var err error
	if destination.Is6() {
		from := &windows.RawSockaddrInet6{Family: windows.AF_INET6, Addr: source.As16()}
		to := &windows.RawSockaddrInet6{Family: windows.AF_INET6, Addr: destination.As16()}
		count, _, err = icmpEchoV6.Call(handle, 0, 0, 0, uintptr(unsafe.Pointer(from)), uintptr(unsafe.Pointer(to)),
			uintptr(unsafe.Pointer(first)), uintptr(len(data)), 0,
			uintptr(unsafe.Pointer(&reply[0])), uintptr(len(reply)), uintptr(wait))
	} else {
		from, to := source.As4(), destination.As4()
		count, _, err = icmpEcho.Call(handle, 0, 0, 0,
			uintptr(binary.NativeEndian.Uint32(from[:])), uintptr(binary.NativeEndian.Uint32(to[:])),
			uintptr(unsafe.Pointer(first)), uintptr(len(data)), 0,
			uintptr(unsafe.Pointer(&reply[0])), uintptr(len(reply)), uintptr(wait))
	}
	if count == 0 {
		return err
	}
	return nil
}

// sourceTo is the address that a socket outside the tunnel reaches destination
// from. A ping that is sent from there takes the same way.
func (d Direct) sourceTo(ctx context.Context, destination netip.Addr) (netip.Addr, error) {
	dialer := net.Dialer{Control: d.control}
	const anyPort = 9 // nothing is sent there
	conn, err := dialer.DialContext(ctx, "udp", netip.AddrPortFrom(destination, anyPort).String())
	if err != nil {
		return netip.Addr{}, err
	}
	defer conn.Close()
	return conn.LocalAddr().(*net.UDPAddr).AddrPort().Addr().Unmap(), nil
}
