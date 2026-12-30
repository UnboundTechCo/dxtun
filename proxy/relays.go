package proxy

import (
	"context"
	"net"
	"net/netip"
	"sync"
)

// relays are the addresses that the open associations send to.
type relays struct {
	access sync.Mutex
	open   map[netip.AddrPort]int
}

// asks is how often the proxy is asked for a relay that nobody has. A proxy
// with one relay for everyone names the same each time, and that is fine then.
const asks = 5

// add notes that one more association sends to relay. It answers false, and
// notes nothing, when only a relay that nobody has will do and this is none.
func (r *relays) add(relay netip.AddrPort, alone bool) bool {
	r.access.Lock()
	defer r.access.Unlock()
	if alone && r.open[relay] > 0 {
		return false
	}
	if r.open == nil {
		r.open = map[netip.AddrPort]int{}
	}
	r.open[relay]++
	return true
}

func (r *relays) remove(relay netip.AddrPort) {
	r.access.Lock()
	defer r.access.Unlock()
	if r.open[relay]--; r.open[relay] == 0 {
		delete(r.open, relay)
	}
}

// askRelay asks the proxy for an association, and for another one when its
// relay is that of an open one. Xray lets others share the port of every
// socket, and Linux and Android then give the same port out twice: 3 times in
// 100 with 1000 open ones. The datagrams of both would get mixed up.
func (p *Proxy) askRelay(ctx context.Context) (control *net.TCPConn, relay netip.AddrPort, err error) {
	nowhere := netip.AddrPortFrom(netip.IPv4Unspecified(), 0)
	for left := asks; ; left-- {
		control, relay, err = p.ask(ctx, associate, nowhere)
		if err != nil {
			return nil, relay, err
		}
		if !relay.Addr().IsValid() || relay.Addr().IsUnspecified() {
			relay = netip.AddrPortFrom(p.Address.Addr(), relay.Port())
		}
		if p.relays.add(relay, left > 1) {
			return control, relay, nil
		}
		control.Close()
	}
}
