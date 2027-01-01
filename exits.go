package dxtun

import (
	"errors"
	"net"
	"net/netip"
	"sync"
	"syscall"

	"github.com/UnboundTechCo/dxtun/proxy"
	"github.com/UnboundTechCo/dxtun/rules"
)

// exits are the ways out that one app socket has open.
type exits struct {
	access         sync.RWMutex
	closed         bool
	proxy          *proxy.Association
	direct         [2]*net.UDPConn // over IPv4 and IPv6
	sent, received func(bytes int)
	// sendNow is socket.Send, but in tests that play a busy network card.
	sendNow func(conn *net.UDPConn, destination netip.AddrPort, payload []byte) (taken bool)
}

// send sends a datagram on way. It answers false when that is not open, or has no
// room right now. It never waits: all apps would.
func (e *exits) send(way rules.Way, destination netip.AddrPort, payload []byte) bool {
	e.access.RLock()
	defer e.access.RUnlock()
	if way == rules.Proxy {
		if e.proxy == nil {
			return false
		}
		e.sent(len(payload))
		if err := e.proxy.Send(destination, payload); errors.Is(err, syscall.ECONNREFUSED) {
			// Nobody listens there any more. Whoever waits for datagrams
			// from there learns it, and ends the talk.
			e.proxy.Close()
		}
		return true
	}
	conn := e.direct[family(destination)]
	if conn == nil {
		return false
	}
	return e.sendNow(conn, destination, payload)
}

// sendSlowly sends a datagram outside the tunnel when send had no room for it. It
// waits for that, so it is only for a goroutine that nobody else needs.
func (e *exits) sendSlowly(destination netip.AddrPort, payload []byte) {
	e.access.RLock()
	conn := e.direct[family(destination)]
	e.access.RUnlock()
	if conn != nil {
		conn.WriteToUDPAddrPort(payload, destination)
	}
}

func family(destination netip.AddrPort) int {
	if destination.Addr().Is6() {
		return 1
	}
	return 0
}

// keep notes a way out that was opened, or closes it if the talk is over.
func (e *exits) keep(note, close func()) error {
	e.access.Lock()
	defer e.access.Unlock()
	if e.closed {
		close()
		return net.ErrClosed
	}
	note()
	return nil
}

// areDirect tells whether a socket outside the tunnel is among them.
func (e *exits) areDirect() bool {
	e.access.RLock()
	defer e.access.RUnlock()
	return e.direct[0] != nil || e.direct[1] != nil
}

func (e *exits) close() {
	e.access.Lock()
	defer e.access.Unlock()
	e.closed = true
	if e.proxy != nil {
		e.proxy.Close()
	}
	for _, conn := range e.direct {
		if conn != nil {
			conn.Close()
		}
	}
}
