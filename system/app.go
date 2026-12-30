//go:build windows || (linux && !android)

package system

import (
	"context"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"
)

// appTime is how long an app waits for anything.
const appTime = 3 * time.Second

// playApp does one thing and prints what came of it:
//
//	tcp ADDRESS       connects, says "hello" and prints the reply
//	udp ADDRESS       the same with a datagram
//	ask SERVER NAME   looks name up at one DNS server
//	name NAME         looks name up the way this computer does
//	take ADDRESS N    downloads over N connections and prints the Mbit/s
//	give ADDRESS N    uploads
func playApp(what string) {
	words := strings.Fields(what)
	ctx, cancel := context.WithTimeout(context.Background(), appTime)
	defer cancel()
	switch words[0] {
	case "tcp", "udp":
		fmt.Print(hello(ctx, words[0], words[1]))
	case "ask":
		fmt.Print(lookUp(ctx, &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return new(net.Dialer).DialContext(ctx, network, words[1])
		}}, words[2]))
	case "name":
		fmt.Print(lookUp(ctx, net.DefaultResolver, words[1]))
	case "take":
		fmt.Print(load(ctx, words[1], words[2], net.Conn.Read))
	case "give":
		fmt.Print(load(ctx, words[1], words[2], net.Conn.Write))
	}
}

// hello says it to address and gives the reply, or why there is none.
func hello(ctx context.Context, network, address string) string {
	conn, err := new(net.Dialer).DialContext(ctx, network, address)
	if err != nil {
		return reason(err)
	}
	defer conn.Close()
	return greet(conn)
}

// TalkTo opens a connection of this program, which is one of the core's, and
// gives what says hello over it and tells what came back.
func TalkTo(t *testing.T, network, address string) (greeting func() string) {
	t.Helper()
	conn, err := net.DialTimeout(network, address, appTime)
	if err != nil {
		t.Fatalf("%s %s: %v", network, address, err)
	}
	t.Cleanup(func() { conn.Close() })
	return func() string { return greet(conn) }
}

func greet(conn net.Conn) string {
	conn.SetDeadline(time.Now().Add(appTime))
	conn.Write([]byte("hello"))
	reply := make([]byte, 100)
	size, err := conn.Read(reply)
	if err != nil {
		return reason(err)
	}
	return string(reply[:size])
}

func lookUp(ctx context.Context, resolver *net.Resolver, name string) string {
	addresses, err := resolver.LookupNetIP(ctx, "ip4", name+".")
	if err != nil {
		return reason(err)
	}
	return addresses[0].Unmap().String()
}

// reason is an error in one word, the same on every system.
func reason(err error) string {
	text := err.Error()
	for _, known := range []string{"refused", "reset", "no such host", "unreachable"} {
		if strings.Contains(text, known) {
			return known
		}
	}
	if timeout, ok := err.(net.Error); ok && timeout.Timeout() {
		return "timeout"
	}
	return text
}
