//go:build unix

package tunneltest

import (
	"bytes"
	"context"
	"errors"
	"net/netip"
	"time"

	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/adapters/gonet"
	"gvisor.dev/gvisor/pkg/tcpip/header"
	"gvisor.dev/gvisor/pkg/tcpip/transport/icmp"
	"gvisor.dev/gvisor/pkg/tcpip/transport/udp"
	"gvisor.dev/gvisor/pkg/waiter"
)

func fullAddress(address netip.AddrPort) tcpip.FullAddress {
	return tcpip.FullAddress{NIC: nic, Addr: tcpip.AddrFromSlice(address.Addr().AsSlice()), Port: address.Port()}
}

// Dial connects an app to address over TCP.
func (p *Phone) Dial(ctx context.Context, address string) (*gonet.TCPConn, error) {
	target, err := netip.ParseAddrPort(address)
	if err != nil {
		return nil, err
	}
	return gonet.DialContextTCP(ctx, p.stack, fullAddress(target), protocolOf(target.Addr()))
}

// DialFrom connects an app to address from a port of its own choice.
func (p *Phone) DialFrom(ctx context.Context, port uint16, address string) (*gonet.TCPConn, error) {
	target, err := netip.ParseAddrPort(address)
	if err != nil {
		return nil, err
	}
	local := tcpip.FullAddress{NIC: nic, Addr: tcpip.AddrFromSlice(Address4.Addr().AsSlice()), Port: port}
	return gonet.DialTCPWithBind(ctx, p.stack, local, fullAddress(target), protocolOf(target.Addr()))
}

// ListenUDP opens an app's UDP socket that talks to any IPv4 address.
func (p *Phone) ListenUDP() (*gonet.UDPConn, error) {
	return gonet.DialUDP(p.stack, &tcpip.FullAddress{NIC: nic}, nil, protocolOf(Address4.Addr()))
}

// DialUDP opens an app's UDP socket that talks to address only, which hears
// when it is refused.
func (p *Phone) DialUDP(address string) (*gonet.UDPConn, error) {
	target, err := netip.ParseAddrPort(address)
	if err != nil {
		return nil, err
	}
	queue := new(waiter.Queue)
	endpoint, failure := p.stack.NewEndpoint(udp.ProtocolNumber, protocolOf(target.Addr()), queue)
	if failure != nil {
		return nil, errors.New(failure.String())
	}
	if failure := endpoint.Connect(fullAddress(target)); failure != nil {
		endpoint.Close()
		return nil, errors.New(failure.String())
	}
	// A reader is only woken by a datagram. An error is to wake it as well.
	refused := waiter.NewFunctionEntry(waiter.EventErr, func(waiter.EventMask) {
		go queue.Notify(waiter.ReadableEvents)
	})
	queue.EventRegister(&refused)
	return gonet.NewUDPConn(queue, endpoint), nil
}

// ErrNoReply is a ping nobody answered in time.
var ErrNoReply = errors.New("no reply")

// Ping sends an echo request to address and waits for its reply.
func (p *Phone) Ping(address string, payload []byte, wait time.Duration) (time.Duration, error) {
	target, err := netip.ParseAddr(address)
	if err != nil {
		return 0, err
	}
	var queue waiter.Queue
	entry, readable := waiter.NewChannelEntry(waiter.ReadableEvents | waiter.EventErr)
	queue.EventRegister(&entry)
	defer queue.EventUnregister(&entry)
	endpoint, failure := p.stack.NewEndpoint(icmp.ProtocolNumber4, protocolOf(target), &queue)
	if failure != nil {
		return 0, errors.New(failure.String())
	}
	defer endpoint.Close()
	if failure := endpoint.Connect(fullAddress(netip.AddrPortFrom(target, 0))); failure != nil {
		return 0, errors.New(failure.String())
	}
	request := header.ICMPv4(make([]byte, header.ICMPv4MinimumSize+len(payload)))
	request.SetType(header.ICMPv4Echo)
	copy(request.Payload(), payload)
	started := time.Now()
	if _, failure := endpoint.Write(bytes.NewReader(request), tcpip.WriteOptions{}); failure != nil {
		return 0, errors.New(failure.String())
	}
	select {
	case <-readable:
		var reply bytes.Buffer
		if _, failure := endpoint.Read(&reply, tcpip.ReadOptions{}); failure != nil {
			return 0, errors.New(failure.String())
		}
		return time.Since(started), nil
	case <-time.After(wait):
		return 0, ErrNoReply
	}
}
