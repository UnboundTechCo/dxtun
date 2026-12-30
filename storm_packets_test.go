//go:build unix

package dxtun

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/netip"
	"time"

	"golang.org/x/net/dns/dnsmessage"

	"github.com/UnboundTechCo/dxtun/tunneltest"
)

// sayUDP sends some datagrams and wants one of them back at least.
func (s *storm) sayUDP(r *rand.Rand) bool { return s.sendsUDP(somewhere(r, tunneltest.PortEcho), r) }

func (s *storm) sendsUDP(address string, r *rand.Rand) bool {
	conn, err := s.phone.DialUDP(address)
	if err != nil {
		return false
	}
	defer conn.Close()
	var said [][]byte
	for range 1 + r.IntN(5) {
		said = append(said, text(r, 9000))
		conn.Write(said[len(said)-1])
	}
	conn.SetDeadline(time.Now().Add(time.Second))
	return s.hears(conn, said) > 0
}

// hears counts the datagrams that come back, until none does or all did.
func (s *storm) hears(conn net.Conn, said [][]byte) (count int) {
	buffer := make([]byte, 1<<16)
	for count < len(said) {
		size, err := conn.Read(buffer)
		if err != nil {
			return count
		}
		known := false
		for _, one := range said {
			known = known || bytes.Equal(one, buffer[:size])
		}
		if !known {
			s.t.Errorf("UDP: heard %d bytes that nobody said", size)
		}
		count++
	}
	return count
}

// addressOf is the address of the name with a number, so that an answer tells
// which name it belongs to.
func addressOf(number uint16) netip.Addr {
	return netip.AddrFrom4([4]byte{198, 18, byte(number >> 8), byte(number)})
}

// named is an internet where every name has its own address.
type named struct{ tunneltest.Everywhere }

func (named) Stream(address netip.AddrPort) func(context.Context, net.Conn) {
	return tunneltest.Everywhere{Names: &tunneltest.Resolver{Address: func(name string) (address netip.Addr) {
		var number uint16
		if _, err := fmt.Sscanf(name, "n%d.example", &number); err != nil {
			return tunneltest.DefaultAddress
		}
		return addressOf(number)
	}}}.Stream(address)
}

// look asks for a name, over UDP or TCP.
func (s *storm) look(r *rand.Rand) bool {
	number, id := uint16(r.IntN(3000)), uint16(r.Uint32())
	message := question(s.t, fmt.Sprintf("n%d.example.", number), dnsmessage.TypeA)
	binary.BigEndian.PutUint16(message, id)
	server := []string{tunneltest.DNS.String(), tunneltest.DNS6.String(), "8.8.8.8:53"}[r.IntN(3)]
	var got []byte
	if r.IntN(4) > 0 {
		conn, err := s.phone.DialUDP(server)
		if err != nil {
			return false
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(soon))
		conn.Write(message)
		got = make([]byte, 4096)
		size, _ := conn.Read(got)
		got = got[:size]
	} else {
		conn := s.dials(server, soon)
		if conn == nil {
			return false
		}
		defer conn.Close()
		conn.Write(append(binary.BigEndian.AppendUint16(nil, uint16(len(message))), message...))
		size := make([]byte, 2)
		io.ReadFull(conn, size)
		got = make([]byte, binary.BigEndian.Uint16(size))
		if _, err := io.ReadFull(conn, got); err != nil {
			return false
		}
	}
	var answer dnsmessage.Message
	if len(got) == 0 || answer.Unpack(got) != nil || answer.RCode == dnsmessage.RCodeServerFailure {
		return false
	}
	if found := first(answer); answer.ID != id || found != addressOf(number).String() {
		s.t.Errorf("asked %d for %v, got %d with %q", id, addressOf(number), answer.ID, found)
	}
	return true
}

func (s *storm) finds(name string) {
	conn, err := s.phone.DialUDP(tunneltest.DNS.String())
	if err != nil {
		return
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(soon))
	conn.Write(question(s.t, name, dnsmessage.TypeA))
	conn.Read(make([]byte, 4096))
}

// quic sends the beginning of a QUIC connection, or only a part of it.
func (s *storm) quic(r *rand.Rand) bool {
	conn, err := s.phone.DialUDP(somewhere(r, 443))
	if err != nil {
		return false
	}
	defer conn.Close()
	from := r.IntN(len(s.hello))
	for _, datagram := range s.hello[from:] {
		conn.Write(datagram)
	}
	conn.SetDeadline(time.Now().Add(time.Second))
	return s.hears(conn, s.hello[from:]) > 0
}

// pings asks an address behind the proxy, for which the tunnel answers.
func (s *storm) pings(r *rand.Rand) bool {
	_, err := s.phone.Ping("192.0.2.1", text(r, 100), time.Second)
	return err == nil
}

func (s *storm) nonsense(r *rand.Rand) bool {
	for range r.IntN(40) {
		s.phone.Put(tunneltest.Nonsense(r))
	}
	return true
}
