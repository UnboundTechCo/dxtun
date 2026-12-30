package adapter

import (
	"context"
	"math/bits"
	"net/netip"
	"strings"

	"golang.org/x/sys/windows"
	"golang.zx2c4.com/wireguard/windows/tunnel/winipcfg"

	"github.com/UnboundTechCo/dxtun/direct"
)

const (
	unicastInterface   = 31 // IP_UNICAST_IF, and IPV6_UNICAST_IF too
	multicastInterface = 9  // IP_MULTICAST_IF, and IPV6_MULTICAST_IF too
)

// Prepare takes a socket out of the tunnel: it uses the best interface beside
// it, whatever the routes say.
func (a *Adapter) Prepare(network string, descriptor uintptr) error {
	family, level := winipcfg.AddressFamily(windows.AF_INET), windows.IPPROTO_IP
	if strings.HasSuffix(network, "6") {
		family, level = windows.AF_INET6, windows.IPPROTO_IPV6
	}
	way, err := a.outside.way(family)
	if err != nil {
		return err
	}
	index := way.index
	if family == windows.AF_INET {
		index = bits.ReverseBytes32(index) // it stands where an address may
	}
	socket := windows.Handle(descriptor)
	if err := windows.SetsockoptInt(socket, level, unicastInterface, int(int32(index))); err != nil {
		return err
	}
	if strings.HasPrefix(network, "udp") {
		return windows.SetsockoptInt(socket, level, multicastInterface, int(int32(index)))
	}
	return nil
}

// LookUp asks the servers of the network for the IPv4 addresses of name,
// outside the tunnel (E8).
func (a *Adapter) LookUp(ctx context.Context, name string) ([]netip.Addr, error) {
	way, err := a.outside.way(windows.AF_INET)
	if err != nil {
		return nil, err
	}
	servers, err := way.id.DNS()
	if err != nil {
		return nil, err
	}
	if servers = a.options.others(servers); len(servers) == 0 {
		return nil, errNoServers
	}
	return direct.Direct{Prepare: a.Prepare}.LookUp(ctx, servers, name)
}
