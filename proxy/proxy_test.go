package proxy

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/UnboundTechCo/dxtun/socket"
	"github.com/UnboundTechCo/dxtun/tunneltest"
)

func address(text string) netip.AddrPort { return netip.MustParseAddrPort(text) }

func reach(core *tunneltest.Core) *Proxy {
	return &Proxy{Address: netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), uint16(core.Port()))}
}

func soon(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	return ctx
}

// D1, D2: the proxy gets the address, for IPv4 and IPv6.
func TestConnect(t *testing.T) {
	core := tunneltest.NewCore(t)
	for _, target := range []string{"93.184.216.34:80", "[2606:2800:220:1::1]:80"} {
		conn, err := reach(core).Connect(soon(t), address(target))
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		io.WriteString(conn, "who are you?")
		answer := make([]byte, 100)
		n, err := conn.Read(answer)
		if string(answer[:n]) != target {
			t.Errorf("%s answered as %q, %v", target, answer[:n], err)
		}
	}
	if names := core.Names(); len(names) > 0 {
		t.Errorf("the proxy was asked for names: %v", names)
	}
}

func TestARefusalIsTold(t *testing.T) {
	core := tunneltest.NewCore(t)
	_, err := reach(core).Connect(soon(t), address("93.184.216.34:81"))
	if refusal := Refusal(0); !errors.As(err, &refusal) || refusal != 5 {
		t.Errorf("got %v, want refusal 5", err)
	}
	core.WithoutUDP(true)
	_, err = reach(core).Associate(soon(t), socket.NewBuffers(2000), 0)
	if refusal := Refusal(0); !errors.As(err, &refusal) || refusal != 7 {
		t.Errorf("UDP: got %v, want refusal 7", err)
	}
}

// D5: a proxy that is gone fails at once, a silent one until it is given up.
func TestAProxyThatDoesNotAnswer(t *testing.T) {
	core := tunneltest.NewCore(t)
	core.Silence(true)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	started := time.Now()
	_, err := reach(core).Connect(ctx, address("93.184.216.34:80"))
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(started) > time.Second {
		t.Errorf("silent proxy: %v after %v", err, time.Since(started))
	}
	core.Close()
	started = time.Now()
	if _, err := reach(core).Connect(soon(t), address("93.184.216.34:80")); err == nil || time.Since(started) > time.Second {
		t.Errorf("closed proxy: %v after %v", err, time.Since(started))
	}
}

func TestSomethingElseThanSOCKS(t *testing.T) {
	for _, says := range []string{"HTTP/1.1 400 Bad Request\r\n\r\n", "\x05\x00\x04\x00\x00\x01", "\x05\x00\x05\x00\x00\x09", "\x05\x02", "\x05"} {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		go func() {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			defer conn.Close()
			io.WriteString(conn, says)
			conn.SetReadDeadline(time.Now().Add(50 * time.Millisecond))
			io.Copy(io.Discard, conn)
		}()
		proxy := &Proxy{Address: listener.Addr().(*net.TCPAddr).AddrPort()}
		if _, err := proxy.Connect(soon(t), address("93.184.216.34:80")); err == nil {
			t.Errorf("%q counted as a connection", says)
		}
		listener.Close()
	}
}

// D4: one association reaches every address and hears from every address.
func TestAssociate(t *testing.T) {
	core := tunneltest.NewCore(t)
	const room = 52
	buffers := socket.NewBuffers(room + 65535)
	association, err := reach(core).Associate(soon(t), buffers, room)
	if err != nil {
		t.Fatal(err)
	}
	defer association.Close()
	payload := bytes.Repeat([]byte("x"), 1200)
	for _, target := range []string{"93.184.216.34:7", "[2606:2800:220:1::1]:7"} {
		if err := association.Send(address(target), payload); err != nil {
			t.Fatal(err)
		}
		source, buffer, start, end, err := association.Receive()
		if err != nil {
			t.Fatal(err)
		}
		if source != address(target) || start < room || !bytes.Equal((*buffer)[start:end], payload) {
			t.Errorf("%s: got %d bytes from %v at %d", target, end-start, source, start)
		}
		buffers.Return(buffer)
	}

	ended := make(chan struct{})
	go func() {
		association.Ended()
		close(ended)
	}()
	select {
	case <-ended:
		t.Error("ended while the proxy still has it")
	case <-time.After(50 * time.Millisecond):
	}
	core.CutConnections()
	select {
	case <-ended:
	case <-time.After(time.Second):
		t.Error("the end by the proxy was not seen")
	}
}

func FuzzParseHeader(f *testing.F) {
	f.Add([]byte{0, 0, 0, 1, 1, 2, 3, 4, 0, 80, 9})
	f.Add([]byte{0, 0, 0, 4, 1, 2, 3, 4, 0, 80, 9})
	f.Fuzz(func(t *testing.T, datagram []byte) {
		source, size, ok := parseHeader(datagram)
		if ok && (size > len(datagram) || !source.IsValid()) {
			t.Errorf("header of %d in %d bytes, from %v", size, len(datagram), source)
		}
	})
}
