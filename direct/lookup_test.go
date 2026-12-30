package direct

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"testing"

	"golang.org/x/net/dns/dnsmessage"
)

// serverFor answers lookups with address, on loopback. A name other than
// "home.example." does not exist.
func serverFor(t *testing.T, address string) (port uint16, asked func() []string) {
	t.Helper()
	conn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	done := make(chan struct{})
	go func() {
		defer close(done)
		buffer := make([]byte, 1500)
		for {
			size, from, err := conn.ReadFrom(buffer)
			if err != nil {
				return
			}
			var message dnsmessage.Message
			if message.Unpack(buffer[:size]) != nil || len(message.Questions) != 1 {
				continue
			}
			question := message.Questions[0]
			names = append(names, question.Name.String()+question.Type.String())
			message.Response, message.Additionals = true, nil
			if question.Name.String() == "home.example." {
				message.Answers = []dnsmessage.Resource{{
					Header: dnsmessage.ResourceHeader{Name: question.Name, Class: question.Class, TTL: 60},
					Body:   &dnsmessage.AResource{A: netip.MustParseAddr(address).As4()},
				}}
			} else {
				message.RCode = dnsmessage.RCodeNameError
			}
			answer, _ := message.Pack()
			conn.WriteTo(answer, from)
		}
	}()
	return uint16(conn.LocalAddr().(*net.UDPAddr).Port), func() []string { conn.Close(); <-done; return names }
}

// E8, F2: the network's servers are asked for just this name, on a socket
// outside the tunnel.
func TestLookUp(t *testing.T) {
	port, asked := serverFor(t, "192.168.1.9")
	prepared := map[string]int{}
	outside := Direct{Prepare: func(network string, _ uintptr) error { prepared[network]++; return nil }}
	servers := []netip.Addr{loopback}
	got, err := outside.lookUp(t.Context(), servers, port, "home.example")
	if err != nil || fmt.Sprint(got) != "[192.168.1.9]" {
		t.Errorf("got %v, %v", got, err)
	}
	var failure *net.DNSError
	if _, err := outside.lookUp(t.Context(), servers, port, "missing.example"); !errors.As(err, &failure) || !failure.IsNotFound {
		t.Errorf("a name that doesn't exist: %v", err)
	}
	if fmt.Sprint(prepared) != "map[udp4:2]" {
		t.Errorf("prepared %v", prepared)
	}
	if got := fmt.Sprint(asked()); got != "[home.example.TypeA missing.example.TypeA]" {
		t.Errorf("asked for %s", got)
	}

	refusal := errors.New("no")
	inside := Direct{Prepare: func(string, uintptr) error { return refusal }}
	if got, err := inside.lookUp(t.Context(), servers, port, "home.example"); err == nil {
		t.Errorf("asked on a socket that was not prepared: %v", got)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := outside.lookUp(ctx, servers, port, "home.example"); err == nil {
		t.Error("asked although nobody waits any more")
	}
}
