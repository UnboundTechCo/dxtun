package stack

import (
	"bytes"
	"net/netip"
	"testing"
	"time"
)

const (
	phone, server     = "172.18.0.1", "93.184.216.34"
	phoneV6, serverV6 = "fdfe:dcba:9876::1", "2606:2800:220:1::1"
)

func at(address string, port uint16) netip.AddrPort {
	return netip.AddrPortFrom(netip.MustParseAddr(address), port)
}

func (h *heard) wants(t *testing.T, source, destination netip.AddrPort, payload []byte) {
	t.Helper()
	select {
	case got := <-h.datagrams:
		if got.source != source || got.destination != destination || !bytes.Equal(got.content, payload) {
			t.Errorf("%v -> %v: %d bytes, want %v -> %v: %d bytes", got.source, got.destination, len(got.content), source, destination, len(payload))
		}
	case <-time.After(time.Second):
		t.Errorf("a datagram of %d bytes did not arrive", len(payload))
	}
}

// Datagrams in packets that are not plain arrive too.
func TestUnusualPackets(t *testing.T) {
	_, w, h := newStack(t)
	content := datagramOf(1000, 443, "hello")
	const destinationOptions = 60
	for name, packet := range map[string][]byte{
		"plain":        ip(phone, server, protocolUDP, nil, content),
		"with options": ip(phone, server, protocolUDP, []byte{1, 1, 1, 0}, content),
		"padded":       append(ip(phone, server, protocolUDP, nil, content), 0, 0, 0),
	} {
		t.Log(name)
		w.arrive <- packet
		h.wants(t, at(phone, 1000), at(server, 443), []byte("hello"))
	}
	for name, packet := range map[string][]byte{
		"IPv6":              ip(phoneV6, serverV6, protocolUDP, nil, content),
		"IPv6 with options": ip(phoneV6, serverV6, destinationOptions, []byte{protocolUDP, 0, 1, 4, 0, 0, 0, 0}, content),
	} {
		t.Log(name)
		w.arrive <- packet
		h.wants(t, at(phoneV6, 1000), at(serverV6, 443), []byte("hello"))
	}
}

// What is too large for one packet is sent in pieces that another system puts
// together, in whatever order they come.
func TestPieces(t *testing.T) {
	s, w, _ := newStack(t)
	_, other, h := newStack(t)
	for _, ends := range [][2]netip.AddrPort{{at(server, 443), at(phone, 1000)}, {at(serverV6, 443), at(phoneV6, 1000)}} {
		for _, size := range []int{0, 1, 1400, 1452, 1453, 1472, 1473, 1480, 1481, 3000, 9000, 65507} {
			payload := bytes.Repeat([]byte("0123456789"), size/10+1)[:size]
			if err := s.Send(ends[0], ends[1], append(make([]byte, Headroom), payload...)); err != nil {
				t.Fatal(err)
			}
			var packets [][]byte
			for len(w.sent) > 0 {
				packet := w.next()
				if len(packet) > 1500 {
					t.Fatalf("a packet of %d bytes", len(packet))
				}
				if packet[0]>>4 == 4 && sum(packet[:ipv4HeaderSize]) != 0xffff {
					t.Fatal("the header's checksum is wrong")
				}
				packets = append(packets, packet)
			}
			if fits := size+Headroom-4 <= 1500; fits && len(packets) != 1 {
				t.Errorf("%d bytes made %d packets", size, len(packets))
			}
			for i := range packets {
				other.arrive <- packets[len(packets)-1-i]
			}
			h.wants(t, ends[0], ends[1], payload)
		}
	}
	if err := s.Send(at(server, 1), at(phone, 1), make([]byte, Headroom+65508)); err == nil {
		t.Error("a datagram larger than there can be was sent")
	}
}

// The checksums that apps' systems check are right.
func TestChecksums(t *testing.T) {
	s, w, _ := newStack(t)
	for _, ends := range [][2]netip.AddrPort{{at(server, 443), at(phone, 1000)}, {at(serverV6, 443), at(phoneV6, 1000)}} {
		for _, payload := range []string{"", "a", "hello", "\xff\xff\xff\xff"} {
			s.Send(ends[0], ends[1], append(make([]byte, Headroom), payload...))
			packet := w.next()
			datagram := packet[len(packet)-udpHeaderSize-len(payload):]
			if got := sum(pseudo(packet, protocolUDP, len(datagram)), datagram); got != 0xffff {
				t.Errorf("%v, %q: the checksum gives %x", ends[0], payload, got)
			}
		}
	}
}

// A proxy may say that something came from an IPv6 address for an app that has
// an IPv4 one. There is no such packet, and that is no reason to break down.
func TestMixedAddresses(t *testing.T) {
	s, w, _ := newStack(t)
	four, six := netip.MustParseAddrPort("192.0.2.1:7"), netip.MustParseAddrPort("[2001:db8::1]:7")
	for _, pair := range [][2]netip.AddrPort{{four, six}, {six, four}} {
		if err := s.Send(pair[0], pair[1], make([]byte, Headroom+5)); err == nil {
			t.Errorf("sent from %v to %v", pair[0], pair[1])
		}
	}
	if len(w.sent) > 0 {
		t.Error("a packet went out")
	}
}
