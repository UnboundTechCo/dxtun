package tunneltest

import (
	"context"
	"io"
	"net"
	"net/netip"
	"time"
)

// Internet is what a Core reaches: a service for each address.
type Internet interface {
	// Stream gives what answers TCP at address, nil when nothing does.
	Stream(address netip.AddrPort) func(ctx context.Context, conn net.Conn)
	// Packet takes a datagram sent to address; answer sends one back, from
	// any address.
	Packet(address netip.AddrPort, payload []byte, answer func(source netip.AddrPort, payload []byte))
}

// The ports that Everywhere serves at every address.
const (
	PortEcho     = 7    // sends back what it gets
	PortDiscard  = 9    // takes everything
	PortSource   = 19   // sends without end, as fast as it can
	PortPaced    = 20   // sends about 25 Mbit/s, like a good mobile network
	PortDNS      = 53   // resolves names, see Resolver
	PortBanner   = 25   // speaks first, like a mail server
	PortWho      = 80   // reads something, then says which address was asked
	PortClosed   = 81   // refuses
	PortStranger = 5000 // UDP: answers from another address and port as well
)

// Everywhere is an internet with the same services at every address.
type Everywhere struct {
	// Names answers lookups; nil answers every name with DefaultAddress.
	Names *Resolver
}

// Banner is what PortBanner says first.
const Banner = "220 ready\r\n"

// Stranger is who else answers on PortStranger.
var Stranger = netip.MustParseAddrPort("203.0.113.99:6000")

func (e Everywhere) Stream(address netip.AddrPort) func(context.Context, net.Conn) {
	switch address.Port() {
	case PortEcho:
		return func(_ context.Context, conn net.Conn) {
			io.Copy(conn, conn)
			closeWrite(conn)
			io.Copy(io.Discard, conn)
		}
	case PortDiscard:
		return func(_ context.Context, conn net.Conn) { io.Copy(io.Discard, conn) }
	case PortSource:
		return send(64<<10, 0)
	case PortPaced:
		return send(16<<10, 5*time.Millisecond)
	case PortBanner:
		return func(_ context.Context, conn net.Conn) {
			io.WriteString(conn, Banner)
			io.Copy(io.Discard, conn)
		}
	case PortDNS:
		return e.names().serveStream
	case PortClosed:
		return nil
	default:
		return func(_ context.Context, conn net.Conn) {
			first := make([]byte, 4096)
			if _, err := conn.Read(first); err != nil {
				return
			}
			io.WriteString(conn, address.String())
			io.Copy(io.Discard, conn)
		}
	}
}

// send sends without end, size bytes at a time with a pause after each.
func send(size int, pause time.Duration) func(context.Context, net.Conn) {
	return func(_ context.Context, conn net.Conn) {
		chunk := make([]byte, size)
		for {
			if _, err := conn.Write(chunk); err != nil {
				return
			}
			time.Sleep(pause)
		}
	}
}

func (e Everywhere) Packet(address netip.AddrPort, payload []byte, answer func(netip.AddrPort, []byte)) {
	switch address.Port() {
	case PortDiscard, PortClosed:
	case PortDNS:
		if reply := e.names().answer(payload); reply != nil {
			answer(address, reply)
		}
	case PortStranger:
		answer(address, payload)
		answer(Stranger, payload)
	default:
		answer(address, payload)
	}
}

func (e Everywhere) names() *Resolver {
	if e.Names == nil {
		return &Resolver{}
	}
	return e.Names
}

func closeWrite(conn net.Conn) {
	if half, ok := conn.(interface{ CloseWrite() error }); ok {
		half.CloseWrite()
	}
}

// Within waits up to limit for done to hold.
func Within(limit time.Duration, done func() bool) bool {
	for deadline := time.Now().Add(limit); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if done() {
			return true
		}
	}
	return done()
}
