package tunneltest

import (
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// Core stands in for the core: a SOCKS5 proxy on 127.0.0.1 with an internet
// behind it (Internet) that answers at every address.
type Core struct {
	// Internet answers what goes through the proxy. Set it before use.
	Internet Internet

	address string
	fault   atomic.Int32
	noUDP   atomic.Bool
	shares  atomic.Bool
	delay   atomic.Int64
	pause   atomic.Int64

	access   sync.Mutex
	listener net.Listener
	conns    map[net.Conn]struct{}
	streams  []netip.AddrPort
	packets  []netip.AddrPort
	names    []string
}

// NewCore starts a core that answers like Everywhere.
func NewCore(t testing.TB) *Core {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	core := &Core{Internet: Everywhere{}, address: listener.Addr().String(), listener: listener, conns: map[net.Conn]struct{}{}}
	go core.serve(listener)
	t.Cleanup(core.Close)
	return core
}

// Port is where the proxy listens.
func (c *Core) Port() int { return int(netip.MustParseAddrPort(c.address).Port()) }

// WithoutUDP makes the proxy refuse UDP, like a method that carries none.
func (c *Core) WithoutUDP(without bool) { c.noUDP.Store(without) }

// SharePorts lets other sockets share the port of each relay for UDP, as Xray
// does. Linux and Android may then give one out that another relay has.
func (c *Core) SharePorts() { c.shares.Store(true) }

// Delay makes the proxy take that long to answer a request.
func (c *Core) Delay(delay time.Duration) { c.delay.Store(int64(delay)) }

// Pause makes the proxy wait that long after each connection it takes, like a
// phone that lets in only so many a second.
func (c *Core) Pause(pause time.Duration) { c.pause.Store(int64(pause)) }

// Close ends the proxy and everything that runs through it.
func (c *Core) Close() {
	c.access.Lock()
	c.listener.Close()
	c.access.Unlock()
	c.CutConnections()
}

// CutConnections closes what runs through the proxy right now.
func (c *Core) CutConnections() {
	c.access.Lock()
	defer c.access.Unlock()
	for conn := range c.conns {
		conn.Close()
	}
}

// Connections is how many connections the proxy has open.
func (c *Core) Connections() int {
	c.access.Lock()
	defer c.access.Unlock()
	return len(c.conns)
}

// Streams are the addresses the proxy was asked to connect to over TCP, in
// order; Packets those that UDP was sent to, each once in a row; Names the
// host names it was asked for, where a tunnel should ask for none.
func (c *Core) Streams() []netip.AddrPort { return copyOf(c, &c.streams) }
func (c *Core) Packets() []netip.AddrPort { return copyOf(c, &c.packets) }
func (c *Core) Names() []string           { return copyOf(c, &c.names) }

func copyOf[T any](c *Core, list *[]T) []T {
	c.access.Lock()
	defer c.access.Unlock()
	return append([]T(nil), *list...)
}

func (c *Core) serve(listener net.Listener) {
	for {
		conn, err := listener.Accept()
		if errors.Is(err, syscall.EMFILE) {
			time.Sleep(10 * time.Millisecond)
			continue
		} else if err != nil {
			return
		}
		c.access.Lock()
		c.conns[conn] = struct{}{}
		c.access.Unlock()
		go func() {
			defer func() {
				conn.Close()
				c.access.Lock()
				delete(c.conns, conn)
				c.access.Unlock()
			}()
			c.handle(conn)
		}()
		time.Sleep(time.Duration(c.pause.Load()))
	}
}

const (
	socksConnect   = 1
	socksAssociate = 3
	socksOK        = 0
	socksRefused   = 5
	socksNoCommand = 7
)

func (c *Core) handle(conn net.Conn) {
	greeting := make([]byte, 2)
	if _, err := io.ReadFull(conn, greeting); err != nil {
		return
	}
	if _, err := io.CopyN(io.Discard, conn, int64(greeting[1])); err != nil {
		return
	}
	if c.answersWrong(conn) {
		return
	}
	conn.Write([]byte{5, 0})
	request := make([]byte, 3)
	if _, err := io.ReadFull(conn, request); err != nil {
		return
	}
	target, name, err := readAddress(conn)
	if err != nil {
		return
	}
	time.Sleep(time.Duration(c.delay.Load()))
	switch request[1] {
	case socksConnect:
		c.connect(conn, target, name)
	case socksAssociate:
		c.associate(conn)
	default:
		reply(conn, socksNoCommand, netip.AddrPort{})
	}
}

// connect answers a TCP request with the service at target.
func (c *Core) connect(conn net.Conn, target netip.AddrPort, name string) {
	c.access.Lock()
	if name != "" {
		c.names = append(c.names, name)
	} else {
		c.streams = append(c.streams, target)
	}
	c.access.Unlock()
	service := c.Internet.Stream(target)
	if service == nil {
		reply(conn, socksRefused, netip.AddrPort{})
		return
	}
	reply(conn, socksOK, netip.AddrPort{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	service(ctx, conn)
}
