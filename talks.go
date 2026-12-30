package dxtun

import (
	"net/netip"
	"slices"
	"sync"
	"time"

	"github.com/UnboundTechCo/dxtun/names"
)

// Datagram takes a UDP datagram of an app.
func (h *handler) Datagram(source, destination netip.AddrPort, payload []byte) {
	t := (*Tunnel)(h)
	if destination.Port() == dnsPort && names.IsLookup(payload) {
		t.lookUp(source, destination, payload)
		return
	}
	t.talks.take(source, destination, payload)
}

// parties are who a talk is between: the app socket at source and everyone it
// talks to, or only the server, where one is set.
type parties struct{ source, server netip.AddrPort }

// apart are the ports on which each server has a talk of its own. When Xray's
// VLESS or VMess carries a talk whose first address is on one of them, it sends
// all of it there, whatever the datagrams say.
var apart = []uint16{dnsPort, 443}

func partiesOf(source, destination netip.AddrPort) parties {
	if slices.Contains(apart, destination.Port()) {
		return parties{source: source, server: destination}
	}
	return parties{source: source}
}

// talks are the UDP sockets of apps that are in use.
type talks struct {
	tunnel *Tunnel
	opened *opened

	access sync.Mutex
	all    map[parties]*talk
	// refusing is until when the proxy counts as one that carries no UDP.
	refusing time.Time
}

func newTalks(tunnel *Tunnel, most int) *talks {
	return &talks{tunnel: tunnel, opened: newOpened(most), all: map[parties]*talk{}}
}

// take sends a datagram on its way.
func (t *talks) take(source, destination netip.AddrPort, payload []byte) {
	// A talk can end just before it takes one. A new one is not over.
	for range 2 {
		if t.of(partiesOf(source, destination)).take(destination, payload) {
			return
		}
	}
}

// of gives the talk between these.
func (t *talks) of(between parties) *talk {
	t.access.Lock()
	k, found := t.all[between]
	if !found {
		k = newTalk(t.tunnel, between)
		t.all[between] = k
	}
	t.access.Unlock()
	if !found {
		t.opened.add(k)
		if k.ctx.Err() != nil {
			k.Cut() // a reset came meanwhile
		}
	}
	return k
}

func (t *talks) remove(k *talk) {
	t.access.Lock()
	if t.all[k.parties] == k {
		delete(t.all, k.parties)
	}
	t.access.Unlock()
	t.opened.remove(k)
}

// refused notes that the proxy carries no UDP.
func (t *talks) refused() {
	t.access.Lock()
	defer t.access.Unlock()
	t.refusing = time.Now().Add(withoutUDP)
}

func (t *talks) refuses() bool {
	t.access.Lock()
	defer t.access.Unlock()
	return time.Now().Before(t.refusing)
}

// reset ends all of them, and asks the proxy again whether it carries UDP.
func (t *talks) reset() {
	t.access.Lock()
	t.refusing = time.Time{}
	t.access.Unlock()
	t.opened.cut()
}

// moved ends those that go direct. What the apps send next opens new sockets.
func (t *talks) moved() {
	var stuck []*talk
	t.access.Lock()
	for _, k := range t.all {
		if k.exits.areDirect() {
			stuck = append(stuck, k)
		}
	}
	t.access.Unlock()
	for _, k := range stuck {
		k.Cut()
	}
}
