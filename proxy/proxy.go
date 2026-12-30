// Package proxy speaks SOCKS5 (RFC 1928) with the core's proxy on the device.
package proxy

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"time"
)

// Proxy is a SOCKS5 proxy that asks for no password.
type Proxy struct {
	Address netip.AddrPort

	door   door
	relays relays
}

// Refusal is the "no" of a proxy that works: the reply code of RFC 1928,
// section 6.
type Refusal byte

func (r Refusal) Error() string { return fmt.Sprintf("the proxy refused, code %d", byte(r)) }

const (
	version       = 5
	noPassword    = 0
	connect       = 1
	associate     = 3
	succeeded     = 0
	kindIPv4      = 1
	kindName      = 3
	kindIPv6      = 4
	replyFixed    = 4 // version, code, reserved, kind of address
	portSize      = 2
	mostToAddress = 1 + 16 + portSize
)

var errNotSOCKS = errors.New("the proxy does not speak SOCKS5")

// Connect opens a TCP connection to destination through the proxy. It is
// ready once the proxy said yes.
func (p *Proxy) Connect(ctx context.Context, destination netip.AddrPort) (*net.TCPConn, error) {
	conn, _, err := p.ask(ctx, connect, destination)
	return conn, err
}

// ask opens a connection to the proxy and sends one request. bound is the
// address in the answer.
func (p *Proxy) ask(ctx context.Context, command byte, destination netip.AddrPort) (*net.TCPConn, netip.AddrPort, error) {
	leave, err := p.door.enter(ctx)
	if err != nil {
		return nil, netip.AddrPort{}, err
	}
	defer leave()
	// The proxy is on this device: a keepalive would only wake it up.
	dialer := net.Dialer{KeepAlive: -1}
	conn, err := dialer.DialContext(ctx, "tcp", p.Address.String())
	if err != nil {
		return nil, netip.AddrPort{}, err
	}
	// A request that is given up doesn't wait for the answer. This may run
	// when we are back already, so conn has to stay what it is.
	giveUp := context.AfterFunc(ctx, func() { conn.SetDeadline(time.Unix(1, 0)) })
	bound, err := shake(conn, leave, command, destination)
	if !giveUp() && err == nil {
		err = ctx.Err()
	}
	if err != nil {
		conn.Close()
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		return nil, bound, err
	}
	return conn.(*net.TCPConn), bound, nil
}

// shake sends the request and reads the answer. It calls taken once the proxy
// has taken conn: the answer takes as long as the far end does.
func shake(conn net.Conn, taken func(), command byte, destination netip.AddrPort) (netip.AddrPort, error) {
	if _, err := conn.Write([]byte{version, 1, noPassword}); err != nil {
		return netip.AddrPort{}, err
	}
	var method [2]byte
	if _, err := io.ReadFull(conn, method[:]); err != nil {
		return netip.AddrPort{}, err
	}
	taken()
	if method != [2]byte{version, noPassword} {
		return netip.AddrPort{}, errNotSOCKS
	}
	request := make([]byte, 0, 3+mostToAddress)
	request = appendAddress(append(request, version, command, 0), destination)
	if _, err := conn.Write(request); err != nil {
		return netip.AddrPort{}, err
	}
	return readReply(conn)
}

func readReply(conn io.Reader) (netip.AddrPort, error) {
	var head [replyFixed]byte
	if _, err := io.ReadFull(conn, head[:]); err != nil {
		return netip.AddrPort{}, err
	}
	if head[0] != version {
		return netip.AddrPort{}, errNotSOCKS
	}
	if head[1] != succeeded {
		return netip.AddrPort{}, Refusal(head[1])
	}
	size := 0
	switch head[3] {
	case kindIPv4:
		size = 4
	case kindIPv6:
		size = 16
	case kindName:
		var length [1]byte
		if _, err := io.ReadFull(conn, length[:]); err != nil {
			return netip.AddrPort{}, err
		}
		size = int(length[0])
	default:
		return netip.AddrPort{}, errNotSOCKS
	}
	rest := make([]byte, size+portSize)
	if _, err := io.ReadFull(conn, rest); err != nil {
		return netip.AddrPort{}, err
	}
	// A name gives no address, and nobody here needs one then.
	address, _ := netip.AddrFromSlice(rest[:size])
	return netip.AddrPortFrom(address, binary.BigEndian.Uint16(rest[size:])), nil
}

func appendAddress(request []byte, address netip.AddrPort) []byte {
	if ip := address.Addr(); ip.Is4() {
		four := ip.As4()
		request = append(append(request, kindIPv4), four[:]...)
	} else {
		sixteen := ip.As16()
		request = append(append(request, kindIPv6), sixteen[:]...)
	}
	return binary.BigEndian.AppendUint16(request, address.Port())
}
