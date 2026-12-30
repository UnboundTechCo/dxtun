package direct

import (
	"context"
	"encoding/binary"
	"errors"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/UnboundTechCo/dxtun/tunneltest"
)

var loopback = netip.AddrFrom4([4]byte{127, 0, 0, 1})

// checksum is that of RFC 1071.
func checksum(bytes []byte) uint16 {
	var sum uint32
	for i := 0; i+1 < len(bytes); i += 2 {
		sum += uint32(binary.BigEndian.Uint16(bytes[i:]))
	}
	for sum > 0xffff {
		sum = sum>>16 + sum&0xffff
	}
	return ^uint16(sum)
}

// L: a real ping, whose reply carries what the app sent.
func TestPing(t *testing.T) {
	message := []byte{8, 0, 0, 0, 0x12, 0x34, 0, 1, 'h', 'e', 'l', 'l', 'o', '!'}
	binary.BigEndian.PutUint16(message[2:], checksum(message))
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if tunneltest.AnswersPings() {
		reply, err := Direct{}.Ping(ctx, loopback, message)
		if err != nil || reply[0] != 0 || string(reply[4:]) != string(message[4:]) {
			t.Errorf("got % x, %v", reply, err)
		}
	}
	refusal := errors.New("no")
	outside := Direct{Prepare: func(string, uintptr) error { return refusal }}
	if _, err := outside.Ping(ctx, loopback, message); !errors.Is(err, refusal) {
		t.Errorf("sent on a socket that was not prepared: %v", err)
	}
}

// F1: without the preparation there is no connection.
func TestNotPrepared(t *testing.T) {
	refusal := errors.New("no")
	direct := Direct{Prepare: func(string, uintptr) error { return refusal }}
	if conn, err := direct.Connect(t.Context(), netip.AddrPortFrom(loopback, 9)); !errors.Is(err, refusal) {
		t.Errorf("connected: %v, %v", conn, err)
	}
	if conn, err := direct.Listen(t.Context(), false); !errors.Is(err, refusal) {
		t.Errorf("listens: %v, %v", conn, err)
	}
}

// E8: a query is repeated when its answer is lost, and only its own answer
// counts.
func TestAsk(t *testing.T) {
	server, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	go func() {
		buffer := make([]byte, 100)
		for count := 0; ; count++ {
			size, from, err := server.ReadFrom(buffer)
			if err != nil {
				return
			}
			if count > 0 { // the first one is lost
				server.WriteTo([]byte("another answer"), from)
				server.WriteTo(append(buffer[:size:size], " answered"...), from)
			}
		}
	}()
	answer, err := Direct{}.Ask(t.Context(), server.LocalAddr().(*net.UDPAddr).AddrPort(), []byte("query"))
	if err != nil || string(answer) != "query answered" {
		t.Errorf("got %q, %v", answer, err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, err := (Direct{}).Ask(ctx, netip.AddrPortFrom(loopback, 9), []byte("query")); err == nil {
		t.Error("nobody answered, and it did not say so")
	}
}
