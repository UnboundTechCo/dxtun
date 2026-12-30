package dxtun

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"sync"
	"syscall"

	"github.com/UnboundTechCo/dxtun/proxy"
	"github.com/UnboundTechCo/dxtun/rules"
	"github.com/UnboundTechCo/dxtun/socket"
	"github.com/UnboundTechCo/dxtun/stack"
)

// exits are the ways out that one app socket has open.
type exits struct {
	access         sync.RWMutex
	closed         bool
	proxy          *proxy.Association
	direct         [2]*net.UDPConn // over IPv4 and IPv6
	sent, received func(bytes int)
}

// send sends a datagram on way. It answers false when that is not open.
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
	socket.Send(conn, destination, payload)
	return true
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

var errNoUDP = errors.New("the proxy carries no UDP")

// open opens way for datagrams to destination, unless it is open.
func (k *talk) open(way rules.Way, destination netip.AddrPort) error {
	k.exits.access.RLock()
	open := way == rules.Refuse ||
		way == rules.Proxy && k.exits.proxy != nil ||
		way == rules.Direct && k.exits.direct[family(destination)] != nil
	k.exits.access.RUnlock()
	if open {
		return nil
	}
	ctx, cancel := context.WithTimeout(k.ctx, openWithin)
	defer cancel()
	k.inLine.Store(true)
	taken, err := k.tunnel.memory.enter(ctx)
	k.inLine.Store(false)
	if err != nil {
		return err
	}
	if way == rules.Proxy {
		err = k.openProxy(ctx, destination.Port(), taken)
	} else {
		err = k.openDirect(ctx, destination, taken)
	}
	if err != nil {
		taken.leave()
		if k.ctx.Err() == nil {
			k.tunnel.note(way, err)
		}
		return err
	}
	k.tunnel.tasks.When(k.ctx, taken.leave)
	return nil
}

func (k *talk) openProxy(ctx context.Context, port uint16, taken *place) error {
	t := k.tunnel
	if k.exits.sent == nil {
		k.exits.sent, k.exits.received = t.config.Watcher.Conversation(port)
	}
	if t.talks.refuses() {
		return errNoUDP
	}
	association, err := t.proxy.Associate(ctx, t.datagrams, stack.Headroom)
	if err != nil {
		var refusal proxy.Refusal
		if errors.As(err, &refusal) {
			t.talks.refused()
		}
		return err
	}
	if err := k.exits.keep(func() { k.exits.proxy = association }, association.Close); err != nil {
		return err
	}
	t.tasks.Go(func() {
		defer k.Cut()
		association.Ended()
	})
	t.tasks.Go(func() {
		defer k.Cut()
		for {
			source, buffer, start, end, err := association.Receive()
			if err != nil {
				return
			}
			taken.answered()
			k.give(source, buffer, start, end)
			k.exits.received(end - start)
		}
	})
	return nil
}

func (k *talk) openDirect(ctx context.Context, destination netip.AddrPort, taken *place) error {
	t, overIPv6 := k.tunnel, destination.Addr().Is6()
	conn, err := t.direct.Listen(ctx, overIPv6)
	if err != nil {
		return err
	}
	reader, err := socket.NewReader(conn, t.datagrams, stack.Headroom)
	if err != nil {
		conn.Close()
		return err
	}
	if err := k.exits.keep(func() { k.exits.direct[family(destination)] = conn }, func() { conn.Close() }); err != nil {
		return err
	}
	t.tasks.Go(func() {
		defer k.Cut()
		for {
			buffer, size, from, err := reader.NextFrom()
			if err != nil {
				return
			}
			taken.answered()
			k.give(from, buffer, stack.Headroom, stack.Headroom+size)
		}
	})
	return nil
}

// give hands the app the datagram from source that buffer holds from start to
// end, and returns the buffer.
func (k *talk) give(source netip.AddrPort, buffer *[]byte, start, end int) {
	k.moved.Again()
	k.given.Store(true)
	k.tunnel.stack.Send(source, k.source, (*buffer)[start-stack.Headroom:end])
	k.tunnel.datagrams.Return(buffer)
}
