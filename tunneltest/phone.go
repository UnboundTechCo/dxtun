// Package tunneltest plays the two sides of a tunnel in memory: the apps of a
// device (Phone) and the core's proxy with the internet behind it (Core). A
// tunnel gets the Phone's descriptor like the one of a VPN interface, so the
// same tests run against any engine, without rights and without a device.
package tunneltest

import (
	"context"
	"io"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"

	"gvisor.dev/gvisor/pkg/buffer"
	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/header"
	"gvisor.dev/gvisor/pkg/tcpip/link/channel"
	"gvisor.dev/gvisor/pkg/tcpip/network/ipv4"
	"gvisor.dev/gvisor/pkg/tcpip/network/ipv6"
	"gvisor.dev/gvisor/pkg/tcpip/stack"
	"gvisor.dev/gvisor/pkg/tcpip/transport/icmp"
	"gvisor.dev/gvisor/pkg/tcpip/transport/tcp"
	"gvisor.dev/gvisor/pkg/tcpip/transport/udp"

	"github.com/UnboundTechCo/dxtun/device"
)

// The addresses an app gives the interface, and the DNS server it names.
var (
	Address4 = netip.MustParsePrefix("172.18.0.1/30")
	Address6 = netip.MustParsePrefix("fdfe:dcba:9876::1/126")
	DNS      = netip.MustParseAddrPort("172.18.0.2:53")
	DNS6     = netip.MustParseAddrPort("[fdfe:dcba:9876::2]:53")
)

const nic = 1

// Phone is the device the tunnel runs on, seen by its apps: a network stack
// of its own whose only way out is the tunnel's interface.
type Phone struct {
	// Descriptor is the tunnel's end of the interface. Windows has none for it:
	// there only Interface opens it.
	Descriptor int

	// Sent and Received count the packets on the interface, and Full those
	// that found no room there.
	Sent, Received, Full atomic.Int64

	stack *stack.Stack
	link  *channel.Endpoint
	wire  io.ReadWriter
	open  func() (device.Device, error)
}

// NewPhone starts a device whose interface has the given MTU.
func NewPhone(t testing.TB, mtu int) *Phone {
	t.Helper()
	descriptor, wire, open := newWire(t)
	phone := &Phone{
		Descriptor: descriptor,
		stack: stack.New(stack.Options{
			NetworkProtocols: []stack.NetworkProtocolFactory{
				// 127.0.0.1 stands in for the network the device is on.
				ipv4.NewProtocolWithOptions(ipv4.Options{AllowExternalLoopbackTraffic: true}),
				ipv6.NewProtocolWithOptions(ipv6.Options{AllowExternalLoopbackTraffic: true}),
			},
			TransportProtocols: []stack.TransportProtocolFactory{tcp.NewProtocol, udp.NewProtocol, icmp.NewProtocol4, icmp.NewProtocol6},
		}),
		link: channel.New(4096, uint32(mtu), ""),
		wire: wire,
		open: open,
	}
	if err := phone.stack.CreateNIC(nic, phone.link); err != nil {
		t.Fatal(err)
	}
	for _, prefix := range []netip.Prefix{Address4, Address6} {
		protocol := tcpip.ProtocolAddress{
			Protocol:          protocolOf(prefix.Addr()),
			AddressWithPrefix: tcpip.AddrFromSlice(prefix.Addr().AsSlice()).WithPrefix(),
		}
		if err := phone.stack.AddProtocolAddress(nic, protocol, stack.AddressProperties{}); err != nil {
			t.Fatal(err)
		}
	}
	phone.stack.SetRouteTable([]tcpip.Route{
		{Destination: header.IPv4EmptySubnet, NIC: nic},
		{Destination: header.IPv6EmptySubnet, NIC: nic},
	})
	// The link has no loss and no delay to speak of, where the first only slows
	// and the second only takes memory.
	recovery, closed := tcpip.TCPRecovery(0), tcpip.TCPTimeWaitTimeoutOption(time.Second)
	phone.stack.SetTransportProtocolOption(tcp.ProtocolNumber, &recovery)
	phone.stack.SetTransportProtocolOption(tcp.ProtocolNumber, &closed)
	go phone.send()
	go phone.receive(mtu)
	t.Cleanup(func() {
		phone.link.Close()
		phone.stack.Close()
	})
	return phone
}

// Interface opens the tunnel's end of the interface, which works on when
// another one that it gave is closed.
func (p *Phone) Interface() (device.Device, error) { return p.open() }

func protocolOf(address netip.Addr) tcpip.NetworkProtocolNumber {
	if address.Is4() {
		return ipv4.ProtocolNumber
	}
	return ipv6.ProtocolNumber
}

// send puts what the apps send on the wire.
func (p *Phone) send() {
	var frame []byte
	for {
		packet := p.link.ReadContext(context.Background())
		if packet == nil {
			return
		}
		frame = frame[:0]
		view := packet.ToView()
		if headerSize() > 0 {
			frame = append(frame, 0, 0, 0, family(view.AsSlice()))
		}
		frame = append(frame, view.AsSlice()...)
		view.Release()
		packet.DecRef()
		p.Sent.Add(1)
		if _, err := p.wire.Write(frame); err != nil {
			if !full(err) {
				return
			}
			p.Full.Add(1)
		}
	}
}

// receive gives the apps what the tunnel puts on the wire.
func (p *Phone) receive(mtu int) {
	frame := make([]byte, headerSize()+mtu+1)
	for {
		size, err := p.wire.Read(frame)
		if err != nil {
			return
		}
		if size <= headerSize() {
			continue
		}
		p.Received.Add(1)
		packet := frame[headerSize():size]
		protocol := ipv4.ProtocolNumber
		if packet[0]>>4 == 6 {
			protocol = ipv6.ProtocolNumber
		}
		received := stack.NewPacketBuffer(stack.PacketBufferOptions{Payload: buffer.MakeWithData(packet)})
		p.link.InjectInbound(protocol, received)
		received.DecRef()
	}
}
