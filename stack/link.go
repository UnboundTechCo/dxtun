package stack

import (
	"errors"
	"os"
	"sync"
	"sync/atomic"

	"gvisor.dev/gvisor/pkg/buffer"
	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/header"
	netstack "gvisor.dev/gvisor/pkg/tcpip/stack"

	"github.com/UnboundTechCo/dxtun/device"
)

// link joins the device to the stack: it reads every packet, takes UDP and
// ping out itself, and leaves the rest to the stack.
type link struct {
	device device.Device
	stack  *Stack
	mtu    atomic.Uint32
	frames sync.Pool

	access     sync.RWMutex
	dispatcher netstack.NetworkDispatcher
	reading    sync.WaitGroup
}

var _ netstack.LinkEndpoint = (*link)(nil)

func newLink(from device.Device, mtu int, stack *Stack) *link {
	l := &link{device: from, stack: stack}
	l.mtu.Store(uint32(mtu))
	l.frames.New = func() any {
		frame := make([]byte, 0, device.Headroom+mtu)
		return &frame
	}
	return l
}

func (l *link) start() {
	l.reading.Add(1)
	started := l.stack.tasks.Go(func() {
		defer l.reading.Done()
		if err := l.read(); !errors.Is(err, os.ErrClosed) {
			l.stack.handler.Failed(err)
		}
	})
	if !started {
		l.reading.Done()
	}
}

// shut closes the device and waits for the reader.
func (l *link) shut() {
	l.device.Close()
	l.reading.Wait()
}

// batch is how many packets are read together at most. The app hears of them
// with one acknowledgement instead of many, which costs half as much.
const batch = 32

func (l *link) read() error {
	// Room for the largest MTU there is: a packet that is longer than what
	// we were told would be cut short.
	const size = device.Headroom + LargestMTU
	room := make([]byte, batch*size)
	frames := make([][]byte, batch)
	for i := range frames {
		frames[i] = room[i*size : (i+1)*size : (i+1)*size]
	}
	for {
		packets, err := l.device.Read(frames)
		if err != nil {
			return err
		}
		for _, packet := range packets {
			l.arrived(packet)
		}
	}
}

func (l *link) arrived(packet []byte) {
	if len(packet) == 0 {
		return
	}
	if source, destination, payload, ok := parseUDP(packet); ok {
		l.stack.handler.Datagram(source, destination, payload)
		return
	}
	if source, destination, message, ok := parsePing(packet); ok && l.stack.handler.Ping(source, destination, message) {
		return
	}
	var protocol tcpip.NetworkProtocolNumber
	switch packet[0] >> 4 {
	case 4:
		protocol = header.IPv4ProtocolNumber
	case 6:
		protocol = header.IPv6ProtocolNumber
	default:
		return
	}
	l.access.RLock()
	dispatcher := l.dispatcher
	l.access.RUnlock()
	if dispatcher == nil {
		return
	}
	received := netstack.NewPacketBuffer(netstack.PacketBufferOptions{Payload: buffer.MakeWithData(packet)})
	dispatcher.DeliverNetworkPacket(protocol, received)
	received.DecRef()
}

// WritePackets hands what the stack sends to the device. A packet that can't
// be written is lost, and TCP sends it again.
func (l *link) WritePackets(packets netstack.PacketBufferList) (int, tcpip.Error) {
	written := 0
	for _, packet := range packets.AsSlice() {
		frame := l.frame()
		for _, part := range packet.AsSlices() {
			*frame = append(*frame, part...)
		}
		if err := l.device.Write(*frame); err != nil {
			l.frames.Put(frame)
			return written, &tcpip.ErrClosedForSend{}
		}
		l.frames.Put(frame)
		written++
	}
	return written, nil
}

// frame gives an empty frame with its headroom; the caller puts it back.
func (l *link) frame() *[]byte {
	frame := l.frames.Get().(*[]byte)
	*frame = (*frame)[:device.Headroom]
	return frame
}

func (l *link) Attach(dispatcher netstack.NetworkDispatcher) {
	l.access.Lock()
	defer l.access.Unlock()
	l.dispatcher = dispatcher
}

func (l *link) IsAttached() bool {
	l.access.RLock()
	defer l.access.RUnlock()
	return l.dispatcher != nil
}

func (l *link) MTU() uint32       { return l.mtu.Load() }
func (l *link) SetMTU(mtu uint32) { l.mtu.Store(mtu) }

// Capabilities tells that nobody has to check what the device brings: the
// packets come from this device's own system, which made their checksums.
func (l *link) Capabilities() netstack.LinkEndpointCapabilities {
	return netstack.CapabilityRXChecksumOffload
}

func (l *link) Wait()                                   { l.reading.Wait() }
func (l *link) MaxHeaderLength() uint16                 { return 0 }
func (l *link) LinkAddress() tcpip.LinkAddress          { return "" }
func (l *link) SetLinkAddress(tcpip.LinkAddress)        {}
func (l *link) ARPHardwareType() header.ARPHardwareType { return header.ARPHardwareNone }
func (l *link) AddHeader(*netstack.PacketBuffer)        {}
func (l *link) ParseHeader(*netstack.PacketBuffer) bool { return true }
func (l *link) Close()                                  {}
func (l *link) SetOnCloseAction(func())                 {}
