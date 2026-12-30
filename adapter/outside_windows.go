package adapter

import (
	"sync"

	"golang.zx2c4.com/wireguard/windows/tunnel/winipcfg"

	"github.com/UnboundTechCo/dxtun/direct"
)

// outside knows which interface leads to the internet beside the tunnel. A
// socket that is bound to that one stays out of it (F2).
type outside struct {
	own winipcfg.LUID

	access sync.Mutex
	// known are the best ways out as long as no route changes, and used all
	// that a socket was bound to since the last move.
	known map[winipcfg.AddressFamily]wayOut
	used  map[wayOut]struct{}
	moved func()
}

// wayOut is an interface with a way to the internet over IPv4 or IPv6.
type wayOut struct {
	family winipcfg.AddressFamily
	id     winipcfg.LUID
	index  uint32
}

func (a *Adapter) lookOutside() error {
	a.outside = &outside{own: a.id, known: map[winipcfg.AddressFamily]wayOut{}, used: map[wayOut]struct{}{}}
	routes, err := winipcfg.RegisterRouteChangeCallback(func(_ winipcfg.MibNotificationType, route *winipcfg.MibIPforwardRow2) {
		if route.DestinationPrefix.PrefixLength == 0 && route.InterfaceLUID != a.id {
			a.outside.changed()
		}
	})
	if err != nil {
		return err
	}
	a.later(func() { routes.Unregister() })
	interfaces, err := winipcfg.RegisterInterfaceChangeCallback(func(winipcfg.MibNotificationType, *winipcfg.MibIPInterfaceRow) {
		a.outside.changed()
	})
	if err != nil {
		return err
	}
	a.later(func() { interfaces.Unregister() })
	return nil
}

// OnMove has the adapter call moved when an interface that sockets were bound
// to leads nowhere any more, because the computer is on another network now.
func (a *Adapter) OnMove(moved func()) {
	a.outside.access.Lock()
	defer a.outside.access.Unlock()
	a.outside.moved = moved
}

// changed looks whether the ways out are still there.
func (o *outside) changed() {
	o.access.Lock()
	clear(o.known)
	gone := false
	for way := range o.used {
		gone = gone || !way.leadsOut()
	}
	if gone {
		clear(o.used)
	}
	moved := o.moved
	o.access.Unlock()
	if gone && moved != nil {
		moved()
	}
}

func (w wayOut) leadsOut() bool {
	routes, err := winipcfg.GetIPForwardTable2(w.family)
	if err != nil {
		return true // nobody knows
	}
	for i := range routes {
		if _, ok := cost(&routes[i], w.family); ok && routes[i].InterfaceLUID == w.id {
			return true
		}
	}
	return false
}

// way is the best interface beside the tunnel.
func (o *outside) way(family winipcfg.AddressFamily) (wayOut, error) {
	o.access.Lock()
	defer o.access.Unlock()
	way, found := o.known[family]
	if !found {
		var err error
		if way, err = o.find(family); err != nil {
			return wayOut{}, err
		}
		o.known[family] = way
	}
	o.used[way] = struct{}{}
	return way, nil
}

func (o *outside) find(family winipcfg.AddressFamily) (wayOut, error) {
	routes, err := winipcfg.GetIPForwardTable2(family)
	if err != nil {
		return wayOut{}, err
	}
	best, least := wayOut{}, ^uint64(0)
	for i := range routes {
		if routes[i].InterfaceLUID == o.own {
			continue
		}
		if cost, ok := cost(&routes[i], family); ok && cost < least {
			best, least = wayOut{family, routes[i].InterfaceLUID, routes[i].InterfaceIndex}, cost
		}
	}
	if best.index == 0 {
		return wayOut{}, direct.ErrNoNetwork
	}
	return best, nil
}

// cost is what Windows compares routes by, if route leads to the internet over
// an interface that is up.
func cost(route *winipcfg.MibIPforwardRow2, family winipcfg.AddressFamily) (uint64, bool) {
	if route.DestinationPrefix.PrefixLength != 0 {
		return 0, false
	}
	state, err := route.InterfaceLUID.Interface()
	if err != nil || state.OperStatus != winipcfg.IfOperStatusUp {
		return 0, false
	}
	settings, err := route.InterfaceLUID.IPInterface(family)
	if err != nil {
		return 0, false
	}
	return uint64(route.Metric) + uint64(settings.Metric), true
}
