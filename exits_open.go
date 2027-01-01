package dxtun

import (
	"context"
	"errors"
	"net/netip"

	"github.com/UnboundTechCo/dxtun/proxy"
	"github.com/UnboundTechCo/dxtun/rules"
	"github.com/UnboundTechCo/dxtun/socket"
	"github.com/UnboundTechCo/dxtun/stack"
)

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
