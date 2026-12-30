package dxtun

import (
	"context"
	"errors"
	"net"
	"net/netip"

	"github.com/UnboundTechCo/dxtun/device"
	"github.com/UnboundTechCo/dxtun/split"
)

// Config is what a tunnel is made from. The functions in it may be called from
// many goroutines at once, and must not wait for the tunnel.
type Config struct {
	// Device is the VPN interface, which the tunnel closes in the end, and
	// MTU the size of its packets.
	Device device.Device
	MTU    int
	// Proxy is the core's SOCKS5 proxy on this device.
	Proxy netip.AddrPort
	// Resolver answers the lookups of the apps, asked through the proxy.
	Resolver netip.AddrPort
	// DNS are the addresses the system was told to ask for names.
	DNS []netip.Addr
	// Split is what the user takes out of the tunnel, or puts into it alone.
	Split split.Split

	// Prepare takes a socket of ours out of the tunnel before it is used.
	// It is nil where they are outside by themselves.
	Prepare func(network string, descriptor uintptr) error
	// LookUp asks the device's own resolver; nil asks the one of this
	// process.
	LookUp func(ctx context.Context, name string) ([]netip.Addr, error)
	// Own are the core's own programs, and Owner finds the program behind a
	// connection of network "tcp" or "udp", "" when it can't. Both are nil
	// where the system keeps the core's connections out of the tunnel.
	Own   *split.Apps
	Owner func(network string, source, destination netip.AddrPort) string

	// Watcher is told what goes through the proxy; it may be nil.
	Watcher Watcher
	// Log gets a warning now and then. It never names a host or an address.
	Log func(message string)
	// Crashed gets a bug in the tunnel, which ends it. It may be nil.
	Crashed func(cause any, stack []byte)
	// Small keeps to the little memory that an iPhone gives a VPN. Left tells
	// how many bytes of it the process may still take before the system ends
	// it, and must be quick; nil where there is no such limit.
	Small bool
	Left  func() int64
}

// Watcher is told what the apps send to the proxy and what comes back (I1,
// I2). It must be quick: it is asked while bytes move.
type Watcher interface {
	// Connection notes a new TCP connection and gives what counts its bytes.
	Connection() (sent, received func(bytes int))
	// Conversation is the same for the UDP of one app socket, port being
	// the first that it sends to.
	Conversation(port uint16) (sent, received func(bytes int))
	// Lookup notes a lookup that ended, and whether it was answered.
	Lookup(answered bool)
}

func (c *Config) complete() error {
	switch {
	case c.Device == nil:
		return errors.New("no VPN interface")
	case !c.Proxy.IsValid():
		return errors.New("no proxy")
	case !c.Resolver.IsValid():
		return errors.New("no resolver")
	}
	if c.LookUp == nil {
		c.LookUp = func(ctx context.Context, name string) ([]netip.Addr, error) {
			// The dot keeps the network's search domains out of it.
			return net.DefaultResolver.LookupNetIP(ctx, "ip4", name+".")
		}
	}
	if c.Watcher == nil {
		c.Watcher = nobody{}
	}
	if c.Log == nil {
		c.Log = func(string) {}
	}
	if c.Crashed == nil {
		c.Crashed = func(any, []byte) {}
	}
	return nil
}

// nobody watches.
type nobody struct{}

func ignore(int) {}

func (nobody) Connection() (sent, received func(int))         { return ignore, ignore }
func (nobody) Conversation(uint16) (sent, received func(int)) { return ignore, ignore }
func (nobody) Lookup(bool)                                    {}
