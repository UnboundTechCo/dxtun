package stack

import (
	"context"
	"net"
	"net/netip"
	"time"

	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/adapters/gonet"
	"gvisor.dev/gvisor/pkg/tcpip/header"
	netstack "gvisor.dev/gvisor/pkg/tcpip/stack"
	"gvisor.dev/gvisor/pkg/tcpip/transport/tcp"
	"gvisor.dev/gvisor/pkg/waiter"
)

// Request is a TCP connection that an app asks for. Until it is accepted or
// refused, the app waits.
type Request struct {
	Source, Destination netip.AddrPort

	stack   *Stack
	id      netstack.TransportEndpointID
	inner   *tcp.ForwarderRequest
	settled bool
}

// connect takes one new connection, on a goroutine of its own.
func (s *Stack) connect(inner *tcp.ForwarderRequest) {
	id := inner.ID()
	request := &Request{
		Source:      endpoint(id.RemoteAddress, id.RemotePort),
		Destination: endpoint(id.LocalAddress, id.LocalPort),
		stack:       s, id: id, inner: inner,
	}
	defer request.Refuse()
	s.tasks.Do(func() { s.handler.Connect(request) })
}

// Accept lets the app's connection come about, unless ctx ends before the app
// answered.
func (r *Request) Accept(ctx context.Context) (*Conn, error) {
	if r.settled {
		return nil, net.ErrClosed
	}
	r.settled = true
	conn := &Conn{Source: r.Source, Destination: r.Destination}
	answered := make(chan struct{})
	wait := r.stack.tasks.When(ctx, func() { r.giveUp(answered) })
	inner, err := r.inner.CreateEndpoint(&conn.queue)
	close(answered)
	wait()
	// The app is told with a reset when it doesn't.
	r.inner.Complete(err != nil)
	if err != nil {
		return nil, failed("accept", err)
	}
	conn.TCPConn = gonet.NewTCPConn(&conn.queue, inner)
	conn.endpoint = inner
	conn.entry, conn.arrived = waiter.NewChannelEntry(arrivals)
	conn.queue.EventRegister(&conn.entry)
	return conn, nil
}

// giveUp ends the endpoint that waits for the app's answer. It would do so for
// two minutes, and only its end stops it. It may not even be there yet.
func (r *Request) giveUp(answered <-chan struct{}) {
	network := header.IPv4ProtocolNumber
	if r.Destination.Addr().Is6() {
		network = header.IPv6ProtocolNumber
	}
	for {
		if waiting := r.stack.inner.FindTransportEndpoint(network, tcp.ProtocolNumber, r.id, nic); waiting != nil {
			waiting.Abort()
			return
		}
		select {
		case <-answered:
			return
		case <-time.After(time.Millisecond):
		}
	}
}

// Refuse answers the app with a reset. It does nothing once the request is
// settled.
func (r *Request) Refuse() {
	if !r.settled {
		r.settled = true
		r.inner.Complete(true)
	}
}

// arrivals are the events after which there is something to read, or nothing
// will come any more.
const arrivals = waiter.ReadableEvents | waiter.EventHUp | waiter.EventErr

// Conn is an app's TCP connection.
type Conn struct {
	*gonet.TCPConn
	Source, Destination netip.AddrPort

	endpoint tcpip.Endpoint
	queue    waiter.Queue
	entry    waiter.Entry
	arrived  chan struct{}
}

// Wait returns once Read has something to give, bytes or the end. Who waits
// here needs no buffer meanwhile.
func (c *Conn) Wait() {
	for c.endpoint.Readiness(arrivals) == 0 {
		<-c.arrived
	}
}

// Abort ends the connection at once and tells the app with a reset.
func (c *Conn) Abort() {
	c.endpoint.Abort()
}
