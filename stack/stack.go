// Package stack turns the packets of a VPN interface into TCP connections and
// UDP datagrams, and back. The TCP of it is gVisor's; nothing outside this
// package knows that.
package stack

import (
	"errors"
	"fmt"
	"net/netip"
	"sync/atomic"
	"time"

	"golang.org/x/time/rate"
	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/header"
	"gvisor.dev/gvisor/pkg/tcpip/network/ipv4"
	"gvisor.dev/gvisor/pkg/tcpip/network/ipv6"
	netstack "gvisor.dev/gvisor/pkg/tcpip/stack"
	"gvisor.dev/gvisor/pkg/tcpip/transport/icmp"
	"gvisor.dev/gvisor/pkg/tcpip/transport/tcp"
	"gvisor.dev/gvisor/pkg/tcpip/transport/udp"

	"github.com/UnboundTechCo/dxtun/device"
	"github.com/UnboundTechCo/dxtun/task"
)

// Handler gets what the apps send.
type Handler interface {
	// Connect takes a new TCP connection, each on a goroutine of its own. One
	// that is not accepted when it returns is refused.
	Connect(request *Request)
	// Datagram takes a UDP datagram. It must not wait for anything, and
	// payload is only its own until it returns.
	Datagram(source, destination netip.AddrPort, payload []byte)
	// Ping takes a ping, message being the ICMP message, under the same
	// terms. When it answers false, the stack answers the ping itself.
	Ping(source, destination netip.Addr, message []byte) bool
	// Failed is told once when the interface can't be read any more.
	Failed(err error)
}

// Options is what a stack is made from.
type Options struct {
	Tasks   *task.Group
	Device  device.Device
	MTU     int
	Handler Handler
	// Buffer is how many bytes a TCP connection holds each way at most.
	Buffer int
	// Connections is how many TCP connections may be on their way at once.
	Connections int
}

// LargestMTU is the largest that an interface may have (B3).
const LargestMTU = 9000

const nic = 1

const (
	// timeWait is how long a closed connection's ports stay taken. Nothing
	// is under way for long between the apps and here.
	timeWait = time.Second
	// lingers is how long the app may take to close its side after ours.
	lingers = 10 * time.Second
)

// Stack is the tunnel's end of the apps' connections.
type Stack struct {
	inner   *netstack.Stack
	tasks   *task.Group
	link    *link
	handler Handler
	closing atomic.Bool
	id      atomic.Uint32
}

// New makes a stack for the packets of options.Device, which it closes in the
// end. It reads none before Start.
func New(options Options) (*Stack, error) {
	inner := netstack.New(netstack.Options{
		NetworkProtocols: []netstack.NetworkProtocolFactory{
			// Even a loopback address gets an answer, never silence (C10).
			ipv4.NewProtocolWithOptions(ipv4.Options{AllowExternalLoopbackTraffic: true}),
			ipv6.NewProtocolWithOptions(ipv6.Options{AllowExternalLoopbackTraffic: true}),
		},
		TransportProtocols: []netstack.TransportProtocolFactory{tcp.NewProtocol, udp.NewProtocol, icmp.NewProtocol4, icmp.NewProtocol6},
	})
	ready := false
	defer func() {
		if !ready {
			inner.Close() // also after a bug
		}
	}()
	s := &Stack{inner: inner, tasks: options.Tasks, handler: options.Handler}
	s.link = newLink(options.Device, options.MTU, s)
	if err := s.configure(options); err != nil {
		return nil, err
	}
	ready = true
	return s, nil
}

// Start begins to read packets.
func (s *Stack) Start() { s.link.start() }

func (s *Stack) configure(options Options) error {
	if options.MTU < header.IPv6MinimumMTU || options.MTU > LargestMTU {
		return fmt.Errorf("an MTU of %d", options.MTU)
	}
	if err := s.tuneTCP(options.Buffer); err != nil {
		return err
	}
	if err := s.inner.CreateNIC(nic, s.link); err != nil {
		return failed("add the interface", err)
	}
	// Every address the apps ask for ends here.
	if err := s.inner.SetPromiscuousMode(nic, true); err != nil {
		return failed("take every address", err)
	}
	if err := s.inner.SetSpoofing(nic, true); err != nil {
		return failed("answer from every address", err)
	}
	s.inner.SetRouteTable([]tcpip.Route{
		{Destination: header.IPv4EmptySubnet, NIC: nic},
		{Destination: header.IPv6EmptySubnet, NIC: nic},
	})
	// Every refusal is told, however many there are (C10).
	s.inner.SetICMPLimit(rate.Inf)

	forwarder := tcp.NewForwarder(s.inner, options.Buffer, options.Connections, s.connect)
	s.inner.SetTransportProtocolHandler(tcp.ProtocolNumber, forwarder.HandlePacket)
	s.inner.SetTransportProtocolHandler(udp.ProtocolNumber, s.reassembled)
	return nil
}

func (s *Stack) tuneTCP(buffer int) error {
	const least = 4 << 10
	sack := tcpip.TCPSACKEnabled(true)
	recovery := tcpip.TCPRecovery(0)
	grow := tcpip.TCPModerateReceiveBufferOption(false)
	closed := tcpip.TCPTimeWaitTimeoutOption(timeWait)
	linger := tcpip.TCPLingerTimeoutOption(lingers)
	for _, option := range []tcpip.SettableTransportProtocolOption{
		&tcpip.TCPSendBufferSizeRangeOption{Min: least, Default: buffer, Max: buffer},
		&tcpip.TCPReceiveBufferSizeRangeOption{Min: least, Default: buffer, Max: buffer},
		&sack, &recovery, &grow, &closed, &linger,
	} {
		if err := s.inner.SetTransportProtocolOption(tcp.ProtocolNumber, option); err != nil {
			return failed("set up TCP", err)
		}
	}
	return nil
}

// Close resets the apps' connections, closes the interface and waits until
// nothing of the stack runs any more.
func (s *Stack) Close() {
	if s.closing.Swap(true) {
		return
	}
	s.inner.Close()
	s.link.shut()
	s.inner.Wait()
}

func failed(what string, err tcpip.Error) error {
	return errors.New(what + ": " + err.String())
}
