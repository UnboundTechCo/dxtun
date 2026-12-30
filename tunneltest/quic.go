package tunneltest

import (
	"context"
	"crypto/tls"
	"net"
	"testing"
	"time"

	"golang.org/x/net/quic"
)

// QUICHello gives the datagrams that a QUIC client sends first when it opens
// a connection to name.
func QUICHello(t testing.TB, name string) [][]byte {
	t.Helper()
	server, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	client, err := quic.Listen("udp4", "127.0.0.1:0", nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer client.Close(ctx)
	defer cancel()
	go client.Dial(ctx, "udp4", server.LocalAddr().String(), &quic.Config{
		TLSConfig: &tls.Config{ServerName: name, MinVersion: tls.VersionTLS13, NextProtos: []string{"h3"}},
	})
	var datagrams [][]byte
	buffer := make([]byte, 1<<16)
	server.SetReadDeadline(time.Now().Add(5 * time.Second))
	for {
		size, _, err := server.ReadFrom(buffer)
		if err != nil {
			break
		}
		datagrams = append(datagrams, append([]byte(nil), buffer[:size]...))
		// What belongs together comes at once. The client repeats it later.
		server.SetReadDeadline(time.Now().Add(20 * time.Millisecond))
	}
	if len(datagrams) == 0 {
		t.Fatal("the QUIC client sent nothing")
	}
	return datagrams
}
