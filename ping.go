package dxtun

import (
	"bytes"
	"context"
	"net/netip"

	"github.com/UnboundTechCo/dxtun/direct"
	"github.com/UnboundTechCo/dxtun/rules"
)

// Ping takes a ping of an app. One to the network the device is on goes
// there. All others the stack answers itself: SOCKS5 carries none.
func (h *handler) Ping(source, destination netip.Addr, message []byte) bool {
	t := (*Tunnel)(h)
	flow := rules.Flow{Destination: netip.AddrPortFrom(destination, 0), Names: t.names.Of(destination), Last: true}
	if !direct.CanPing || t.rules.Decide(flow) != rules.Direct {
		return false
	}
	select {
	case t.pings <- struct{}{}:
	default:
		return true // lost, as pings may be
	}
	message = bytes.Clone(message)
	started := t.tasks.Go(func() {
		defer func() { <-t.pings }()
		ctx, cancel := context.WithTimeout(t.current(), pingWithin)
		defer cancel()
		if answer, err := t.direct.Ping(ctx, destination, message); err == nil {
			t.stack.Pong(source, destination, answer)
		}
	})
	if !started {
		<-t.pings
	}
	return true
}
