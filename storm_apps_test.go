//go:build unix

package dxtun

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"time"

	"github.com/UnboundTechCo/dxtun/tunneltest"
)

// app is something that an app does in a storm. It tells whether it worked, and
// fails the test when it got what belongs to another.
type app struct {
	name   string
	always bool // it works whenever the proxy does
	does   func(s *storm, r *rand.Rand) bool
}

var apps = []app{
	{"TCP", true, (*storm).sayTCP},
	{"UDP", true, (*storm).sayUDP},
	{"lookup", true, (*storm).look},
	{"address", true, (*storm).who},
	{"ping", true, (*storm).pings},
	{"direct", true, (*storm).atHome},
	{"QUIC", false, (*storm).quic},
	{"broken off", false, (*storm).breaksOff},
	{"given up", false, (*storm).givesUp},
	{"left open", false, (*storm).leaves},
	{"refused", false, (*storm).isRefused},
	{"nonsense", false, (*storm).nonsense},
}

func somewhere(r *rand.Rand, port int) string { return fmt.Sprintf("192.0.2.%d:%d", r.IntN(256), port) }

func text(r *rand.Rand, most int) []byte {
	text := make([]byte, 8+r.IntN(most))
	for i := range text {
		text[i] = byte(r.Uint32())
	}
	return text
}

func (s *storm) dials(address string, within time.Duration) net.Conn {
	ctx, cancel := context.WithTimeout(s.t.Context(), within)
	defer cancel()
	conn, err := s.phone.Dial(ctx, address)
	if err != nil {
		return nil
	}
	conn.SetDeadline(time.Now().Add(soon))
	return conn
}

// sayTCP sends something over TCP, ends its half and wants all of it back.
func (s *storm) sayTCP(r *rand.Rand) bool { return s.sendsTCP(somewhere(r, tunneltest.PortEcho), r) }

func (s *storm) sendsTCP(address string, r *rand.Rand) bool {
	conn := s.dials(address, soon)
	if conn == nil {
		return false
	}
	defer conn.Close()
	said := text(r, 100<<10)
	go func() {
		conn.Write(said)
		conn.(interface{ CloseWrite() error }).CloseWrite()
	}()
	heard, err := io.ReadAll(conn)
	if !bytes.HasPrefix(said, heard) {
		s.t.Errorf("TCP: said %d bytes, heard %d others", len(said), len(heard))
	}
	return err == nil && len(heard) == len(said)
}

// who asks a server for the address that it was reached at.
func (s *storm) who(r *rand.Rand) bool {
	address := somewhere(r, tunneltest.PortWho)
	conn := s.dials(address, soon)
	if conn == nil {
		return false
	}
	defer conn.Close()
	conn.Write([][]byte{[]byte("hello"), []byte("GET / HTTP/1.1\r\nHo"), {22, 3, 1, 2, 0, 1, 0}}[r.IntN(3)])
	heard := make([]byte, 100)
	size, err := conn.Read(heard)
	if err == nil && string(heard[:size]) != address {
		s.t.Errorf("connected to %s, reached %q", address, heard[:size])
	}
	return err == nil
}

// atHome reaches the network the device is on, where the split says so.
func (s *storm) atHome(r *rand.Rand) bool {
	if s.home == "" {
		return true
	}
	s.finds("direct.example.")
	return s.sendsTCP(s.home, r) && s.sendsUDP(s.home, r)
}

// breaksOff ends a download or an upload somewhere in the middle.
func (s *storm) breaksOff(r *rand.Rand) bool {
	port := []int{tunneltest.PortSource, tunneltest.PortDiscard}[r.IntN(2)]
	conn := s.dials(somewhere(r, port), soon)
	if conn == nil {
		return false
	}
	defer conn.Close()
	var moved int64
	var err error
	if port == tunneltest.PortSource {
		moved, err = io.CopyN(io.Discard, conn, int64(r.IntN(2<<20)))
	} else {
		moved, err = io.Copy(conn, bytes.NewReader(text(r, 1<<20)))
	}
	return err == nil && moved >= 0
}

// givesUp goes away while it is being connected.
func (s *storm) givesUp(r *rand.Rand) bool {
	if conn := s.dials(somewhere(r, tunneltest.PortEcho), r.N(5*time.Millisecond)); conn != nil {
		conn.Close()
	}
	return true
}

// leaves opens something and doesn't use it any more.
func (s *storm) leaves(r *rand.Rand) bool {
	var conn net.Conn
	if r.IntN(2) == 0 {
		conn = s.dials(somewhere(r, []int{tunneltest.PortEcho, tunneltest.PortSource, tunneltest.PortBanner}[r.IntN(3)]), soon)
	} else if talk, err := s.phone.DialUDP(somewhere(r, tunneltest.PortEcho)); err == nil {
		conn = talk
		conn.SetDeadline(time.Now().Add(soon))
	}
	if conn == nil {
		return false
	}
	s.access.Lock()
	s.left = append(s.left, conn)
	s.access.Unlock()
	_, err := conn.Write(text(r, 100))
	return err == nil
}

// isRefused asks for a server where none is, or over IPv6. When names decide
// where something goes, the tunnel connects the app first, to hear a name.
func (s *storm) isRefused(r *rand.Rand) bool {
	address := somewhere(r, tunneltest.PortClosed)
	if r.IntN(2) == 0 {
		address = fmt.Sprintf("[2001:db8::%x]:%d", 1+r.IntN(1<<16-1), tunneltest.PortWho)
	}
	conn := s.dials(address, soon)
	if conn == nil {
		return true
	}
	defer conn.Close()
	if size, err := conn.Read(make([]byte, 1)); s.home == "" || size > 0 || err == nil {
		s.t.Error("connected to where nobody listens")
	}
	return true
}
