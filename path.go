package dxtun

import (
	"net/netip"

	"github.com/UnboundTechCo/dxtun/peek"
	"github.com/UnboundTechCo/dxtun/rules"
)

// path is the way from an app socket to one of those it talks to. It stays
// once it is found. Only the goroutine that sends what waits changes it.
type path struct {
	way     rules.Way
	settled bool
	// held are the first datagrams while the name is looked for in them.
	held  [][]byte
	hello *peek.QUIC
}

// settle finds the way of p, with next being the newest datagram for it. It
// answers false while the name that decides may still come.
func (k *talk) settle(p *path, next datagram) bool {
	t := k.tunnel
	flow := rules.Flow{
		Destination: next.destination,
		App:         t.owner("udp", k.source, next.destination),
		Names:       t.names.Of(next.destination.Addr()),
	}
	way := t.rules.Decide(flow)
	if way == rules.AskName {
		if !next.late && len(p.held) < early {
			if p.hello == nil {
				p.hello = new(peek.QUIC)
				t.tasks.After(nameWithin, func() { k.hurry(next.destination) })
			}
			name, state := p.hello.Add(next.payload)
			if state == peek.NotYet {
				return false
			}
			if state == peek.Found {
				flow.Names = []string{name}
			}
		}
		flow.Last = true
		way = t.rules.Decide(flow)
	}
	k.access.Lock()
	defer k.access.Unlock()
	p.way, p.settled, p.hello = way, true, nil
	return true
}

// hurry settles the way to destination without a name, if that didn't come.
func (k *talk) hurry(destination netip.AddrPort) {
	k.access.Lock()
	defer k.access.Unlock()
	if p := k.paths[destination]; !k.over && p != nil && !p.settled {
		k.wait(datagram{destination: destination, late: true})
	}
}
