package stack

import (
	"bytes"
	"encoding/binary"
	"net/netip"
	"testing"
)

// C10: a refusal quotes the packet it is about, by which the system finds the
// socket that sent it.
func TestRefuse(t *testing.T) {
	s, w, _ := newStack(t)

	s.Refuse(at(phone, 1000), at(server, 443))
	packet := w.next()
	message := packet[ipv4HeaderSize:]
	if sum(packet[:ipv4HeaderSize]) != 0xffff || sum(message) != 0xffff {
		t.Error("a checksum is wrong")
	}
	if !bytes.Equal(message[:2], []byte{3, 3}) || packet[9] != protocolICMP {
		t.Errorf("it says %v", message[:2])
	}
	quotes(t, packet[12:16], packet[16:20], message[8:], 12, ipv4HeaderSize)

	s.Refuse(at(phoneV6, 1000), at(serverV6, 443))
	packet = w.next()
	message = packet[ipv6HeaderSize:]
	if sum(pseudo(packet, protocolICMPv6, len(message)), message) != 0xffff {
		t.Error("the checksum over IPv6 is wrong")
	}
	if !bytes.Equal(message[:2], []byte{1, 4}) || packet[6] != protocolICMPv6 {
		t.Errorf("over IPv6 it says %v", message[:2])
	}
	quotes(t, packet[8:24], packet[24:40], message[8:], 8, ipv6HeaderSize)
}

// quotes checks the quoted packet: from the app's port 1000, to the refusing
// side's 443. Its addresses begin at addresses.
func quotes(t *testing.T, from, to, quoted []byte, addresses, header int) {
	t.Helper()
	size := len(from)
	if !bytes.Equal(quoted[addresses:addresses+size], to) || !bytes.Equal(quoted[addresses+size:addresses+2*size], from) {
		t.Error("it quotes other addresses")
	}
	if source, destination := binary.BigEndian.Uint16(quoted[header:]), binary.BigEndian.Uint16(quoted[header+2:]); source != 1000 || destination != 443 {
		t.Errorf("it quotes the ports %d and %d", source, destination)
	}
}

// Pings that nobody takes are answered by the stack itself, others by Pong.
func TestPings(t *testing.T) {
	s, w, h := newStack(t)
	for _, over := range []struct {
		phone, server          string
		protocol, asks, answer byte
		header                 int
	}{
		{phone, server, protocolICMP, 8, 0, ipv4HeaderSize},
		{phoneV6, serverV6, protocolICMPv6, 128, 129, ipv6HeaderSize},
	} {
		ping := []byte{over.asks, 0, 0, 0, 1, 2, 0, 1, 'h', 'e', 'l', 'l', 'o'}
		packet := ip(over.phone, over.server, over.protocol, nil, ping)
		var covered []byte
		if over.protocol == protocolICMPv6 {
			covered = pseudo(packet, protocolICMPv6, len(ping))
		}
		binary.BigEndian.PutUint16(packet[over.header+2:], ^sum(covered, ping))
		for _, takes := range []bool{false, true} {
			h.takesPings.Store(takes)
			w.arrive <- packet
			got := <-h.pings
			if takes {
				if len(w.sent) > 0 {
					t.Error("the stack answered a ping that was taken")
				}
				s.Pong(got.source.Addr(), got.destination.Addr(), got.content)
			}
			reply := w.next()
			if reply == nil {
				t.Fatalf("no answer from %s", over.server)
			}
			message := reply[over.header:]
			if message[0] != over.answer || !bytes.Equal(message[4:], ping[4:]) {
				t.Errorf("%s answered %v", over.server, message)
			}
			covered = nil
			if over.protocol == protocolICMPv6 {
				covered = pseudo(reply, protocolICMPv6, len(message))
			}
			if sum(covered, message) != 0xffff {
				t.Errorf("%s: the checksum is wrong", over.server)
			}
			if from, _, _, _, ok := parseIP(reply); !ok || from != netip.MustParseAddr(over.server) {
				t.Errorf("the answer comes from %v", from)
			}
		}
	}
}

// Whatever an app sends, nothing breaks.
func FuzzPackets(f *testing.F) {
	s, _, _ := newStack(f)
	content := datagramOf(1000, 443, "hello")
	syn := []byte{3, 232, 1, 187, 0, 0, 0, 1, 0, 0, 0, 0, 0x50, 2, 255, 255, 0, 0, 0, 0}
	f.Add(ip(phone, server, protocolUDP, nil, content))
	f.Add(ip(phone, server, protocolUDP, []byte{1, 1, 1, 0}, content))
	f.Add(ip(phoneV6, serverV6, protocolUDP, nil, content))
	f.Add(ip(phoneV6, serverV6, protocolFragment, []byte{protocolUDP, 0, 0, 1, 0, 0, 0, 7}, content))
	f.Add(ip(phone, server, protocolICMP, nil, []byte{8, 0, 0, 0, 0, 1, 0, 1}))
	f.Add(ip(phoneV6, serverV6, protocolICMPv6, nil, []byte{128, 0, 0, 0, 0, 1, 0, 1}))
	f.Add(ip(phone, server, 6, nil, syn))
	f.Add(ip(phoneV6, serverV6, 6, nil, syn))
	f.Add([]byte{})
	f.Fuzz(func(_ *testing.T, packet []byte) { s.link.arrived(packet) })
}
