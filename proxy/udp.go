package proxy

import (
	"cmp"
	"context"
	"encoding/binary"
	"net"
	"net/netip"
	"sync"

	"github.com/UnboundTechCo/dxtun/socket"
)

// Association carries the UDP datagrams of one app socket through the proxy,
// to and from any address.
type Association struct {
	control *net.TCPConn
	relay   *net.UDPConn
	reader  *socket.Reader
	writer  *socket.Writer
	buffers *socket.Buffers
	leave   func() // gives the relay's address back
}

const (
	// headerIPv4 comes before the payload of each datagram from an IPv4
	// address: reserved, fragment, address (RFC 1928, section 7).
	headerIPv4 = 3 + 1 + 4 + portSize
	headerIPv6 = 3 + 1 + 16 + portSize
)

// Associate asks the proxy to carry UDP. What comes back is read into buffers,
// with at least room bytes before the payload.
func (p *Proxy) Associate(ctx context.Context, buffers *socket.Buffers, room int) (*Association, error) {
	control, address, err := p.askRelay(ctx)
	if err != nil {
		return nil, err
	}
	leave := sync.OnceFunc(func() { p.relays.remove(address) })
	relay, err := net.DialUDP("udp", nil, net.UDPAddrFromAddrPort(address))
	if err != nil {
		control.Close()
		leave()
		return nil, err
	}
	a := &Association{control: control, relay: relay, buffers: buffers, leave: leave}
	a.reader, err = socket.NewReader(relay, buffers, max(room-headerIPv4, 0))
	writer, failed := socket.NewWriter(relay)
	if err = cmp.Or(err, failed); err != nil {
		a.Close()
		return nil, err
	}
	a.writer = writer
	return a, nil
}

// Send sends payload to destination. It never waits.
func (a *Association) Send(destination netip.AddrPort, payload []byte) error {
	buffer := a.buffers.Take()
	defer a.buffers.Return(buffer)
	datagram := appendAddress(append((*buffer)[:0], 0, 0, 0), destination)
	return a.writer.Send(append(datagram, payload...))
}

// Receive waits for the next datagram from anyone. Its payload is buffer from
// start to end; the caller returns the buffer. What is no datagram of the
// proxy is passed over.
func (a *Association) Receive() (source netip.AddrPort, buffer *[]byte, start, end int, err error) {
	for {
		buffer, size, err := a.reader.Next()
		if err != nil {
			return source, nil, 0, 0, err
		}
		offset := a.reader.Offset()
		source, header, ok := parseHeader((*buffer)[offset : offset+size])
		if ok {
			return source, buffer, offset + header, offset + size, nil
		}
		a.buffers.Return(buffer)
	}
}

// parseHeader reads what the proxy puts before a payload.
func parseHeader(datagram []byte) (source netip.AddrPort, size int, ok bool) {
	if len(datagram) < headerIPv4 || datagram[2] != 0 {
		return source, 0, false
	}
	var address netip.Addr
	switch datagram[3] {
	case kindIPv4:
		size, address = headerIPv4, netip.AddrFrom4([4]byte(datagram[4:8]))
	case kindIPv6:
		if len(datagram) < headerIPv6 {
			return source, 0, false
		}
		size, address = headerIPv6, netip.AddrFrom16([16]byte(datagram[4:20])).Unmap()
	default:
		return source, 0, false
	}
	return netip.AddrPortFrom(address, binary.BigEndian.Uint16(datagram[size-portSize:])), size, true
}

// Ended waits until the proxy ends the association, which it does by closing
// the connection it was asked on.
func (a *Association) Ended() {
	// Nothing but the end comes here, and every app socket waits for it.
	said := make([]byte, 1)
	for {
		if _, err := a.control.Read(said); err != nil {
			return
		}
	}
}

// Close ends the association.
func (a *Association) Close() {
	a.control.Close()
	a.relay.Close()
	a.leave()
}
