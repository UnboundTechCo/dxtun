package stack

import (
	"bytes"
	"encoding/binary"
	"net/netip"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/UnboundTechCo/dxtun/device"
	"github.com/UnboundTechCo/dxtun/task"
)

// wire is an interface in memory.
type wire struct {
	arrive, sent chan []byte
	closed       chan struct{}
	once         sync.Once
}

func (w *wire) Read(frames [][]byte) ([][]byte, error) {
	select {
	case packet := <-w.arrive:
		size := copy(frames[0][device.Headroom:], packet)
		return [][]byte{frames[0][device.Headroom : device.Headroom+size]}, nil
	case <-w.closed:
		return nil, os.ErrClosed
	}
}

func (w *wire) Write(frame []byte) error {
	select {
	case w.sent <- bytes.Clone(frame[device.Headroom:]):
	default:
	}
	return nil
}

func (w *wire) Close() error {
	w.once.Do(func() { close(w.closed) })
	return nil
}

// next is the next packet that the stack sent, or nil.
func (w *wire) next() []byte {
	select {
	case packet := <-w.sent:
		return packet
	case <-time.After(time.Second):
		return nil
	}
}

// heard is what a stack told its handler.
type heard struct {
	datagrams, pings chan message
	takesPings       atomic.Bool
	connects         func(*Request) // nil refuses
}

type message struct {
	source, destination netip.AddrPort
	content             []byte
}

func (h *heard) Connect(request *Request) {
	if h.connects != nil {
		h.connects(request)
	}
}

func (h *heard) Datagram(source, destination netip.AddrPort, payload []byte) {
	select {
	case h.datagrams <- message{source, destination, bytes.Clone(payload)}:
	default:
	}
}

func (h *heard) Ping(source, destination netip.Addr, content []byte) bool {
	takes := h.takesPings.Load()
	select {
	case h.pings <- message{netip.AddrPortFrom(source, 0), netip.AddrPortFrom(destination, 0), bytes.Clone(content)}:
	default:
	}
	return takes
}

func (h *heard) Failed(error) {}

func newStack(t testing.TB) (*Stack, *wire, *heard) {
	w := &wire{arrive: make(chan []byte, 100), sent: make(chan []byte, 100), closed: make(chan struct{})}
	h := &heard{datagrams: make(chan message, 1), pings: make(chan message, 1)}
	tasks := task.NewGroup(func(cause any, stack []byte) { t.Errorf("%v\n%s", cause, stack) })
	s, err := New(Options{Tasks: tasks, Device: w, MTU: 1500, Handler: h, Buffer: 64 << 10, Connections: 16})
	if err != nil {
		t.Fatal(err)
	}
	s.Start()
	t.Cleanup(func() { s.Close(); tasks.Close(); tasks.Wait() })
	return s, w, h
}

// ip makes a packet, with extra between its header and the payload, which it
// says is of protocol.
func ip(source, destination string, protocol byte, extra, payload []byte) []byte {
	from, to := netip.MustParseAddr(source), netip.MustParseAddr(destination)
	if from.Is6() {
		packet := make([]byte, ipv6HeaderSize, 1500)
		putIP(packet, from, to, protocol, len(extra)+len(payload))
		return append(append(packet, extra...), payload...)
	}
	packet := make([]byte, ipv4HeaderSize, 1500)
	putIP(packet, from, to, protocol, len(extra)+len(payload))
	packet[0] += byte(len(extra) / 4)
	packet = append(packet, extra...)
	packet[10], packet[11] = 0, 0
	binary.BigEndian.PutUint16(packet[10:], ^sum(packet))
	return append(packet, payload...)
}

func datagramOf(source, destination uint16, payload string) []byte {
	datagram := binary.BigEndian.AppendUint16(nil, source)
	datagram = binary.BigEndian.AppendUint16(datagram, destination)
	datagram = binary.BigEndian.AppendUint16(datagram, uint16(udpHeaderSize+len(payload)))
	return append(append(datagram, 0, 0), payload...)
}

// sum is the Internet checksum of RFC 1071, before it is turned around. Over
// what has its right checksum in it, it is 0xffff.
func sum(parts ...[]byte) uint16 {
	total := 0
	for i, b := range bytes.Join(parts, nil) {
		if i%2 == 0 {
			total += int(b) << 8
		} else {
			total += int(b)
		}
	}
	for total > 0xffff {
		total = total>>16 + total&0xffff
	}
	return uint16(total)
}

// pseudo is what a checksum also covers: addresses, length and protocol.
func pseudo(packet []byte, protocol byte, size int) []byte {
	addresses := packet[12:20]
	if packet[0]>>4 == 6 {
		addresses = packet[8:40]
	}
	return append(bytes.Clone(addresses), 0, protocol, byte(size>>8), byte(size))
}
