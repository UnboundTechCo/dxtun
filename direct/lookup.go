package direct

import (
	"context"
	"net"
	"net/netip"
	"sync/atomic"
)

const dnsPort = 53

// LookUp asks servers, in turns, for the IPv4 addresses of name.
func (d Direct) LookUp(ctx context.Context, servers []netip.Addr, name string) ([]netip.Addr, error) {
	return d.lookUp(ctx, servers, dnsPort, name)
}

func (d Direct) lookUp(ctx context.Context, servers []netip.Addr, port uint16, name string) ([]netip.Addr, error) {
	var asked atomic.Uint32
	dialer := net.Dialer{Control: d.control}
	resolver := net.Resolver{
		PreferGo: true,
		// Go asks a server again on a new connection when no answer comes.
		Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			server := servers[(asked.Add(1)-1)%uint32(len(servers))]
			return dialer.DialContext(ctx, network, netip.AddrPortFrom(server, port).String())
		},
	}
	// The dot keeps the network's search domains out of it.
	return resolver.LookupNetIP(ctx, "ip4", name+".")
}
