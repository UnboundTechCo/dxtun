// Package direct opens the sockets that leave outside the tunnel, to the
// network the device is on.
package direct

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"syscall"
	"time"
)

// Direct opens sockets outside the tunnel.
type Direct struct {
	// Prepare takes a new socket out of the tunnel before it is used, by
	// protecting or binding it (F1, F2). When it fails, so does what the
	// socket was for. It is nil where the sockets of this process are
	// outside by themselves.
	Prepare func(network string, descriptor uintptr) error
}

var (
	// ErrNotPrepared says that the system did not let a socket out of the
	// tunnel.
	ErrNotPrepared = errors.New("the system did not let the socket out of the tunnel")
	// ErrNoNetwork is for Prepare to say why: the device has no network for
	// such a socket, often none with IPv6. That is nothing to warn of.
	ErrNoNetwork = errors.New("no network leads to the internet")
)

func (d Direct) control(network, _ string, conn syscall.RawConn) error {
	var failed error
	if err := conn.Control(func(descriptor uintptr) { failed = d.prepare(network, descriptor) }); err != nil {
		return err
	}
	return failed
}

func (d Direct) prepare(network string, descriptor uintptr) error {
	if d.Prepare == nil {
		return nil
	}
	if err := d.Prepare(network, descriptor); err != nil {
		return fmt.Errorf("%w: %w", ErrNotPrepared, err)
	}
	return nil
}

// Connect opens a TCP connection to destination.
func (d Direct) Connect(ctx context.Context, destination netip.AddrPort) (*net.TCPConn, error) {
	dialer := net.Dialer{
		Control: d.control,
		// Often enough that a router at home keeps the connection in its
		// list, and not so often that a phone's radio stays awake.
		KeepAliveConfig: net.KeepAliveConfig{Enable: true, Idle: 5 * time.Minute, Interval: 75 * time.Second, Count: 9},
	}
	conn, err := dialer.DialContext(ctx, "tcp", destination.String())
	if err != nil {
		return nil, err
	}
	return conn.(*net.TCPConn), nil
}

// Listen opens a UDP socket that reaches and hears everyone, over IPv4 or
// IPv6.
func (d Direct) Listen(ctx context.Context, overIPv6 bool) (*net.UDPConn, error) {
	network := "udp4"
	if overIPv6 {
		network = "udp6"
	}
	listener := net.ListenConfig{Control: d.control}
	conn, err := listener.ListenPacket(ctx, network, ":0")
	if err != nil {
		return nil, err
	}
	return conn.(*net.UDPConn), nil
}

const (
	// askAgain is how long an answer over UDP may take before it is asked
	// for once more: datagrams get lost.
	askAgain      = 2 * time.Second
	longestAnswer = 4096
)

// Ask sends a DNS query to server and gives the answer. It is for names that
// the device's own resolver fails on (E8).
func (d Direct) Ask(ctx context.Context, server netip.AddrPort, query []byte) ([]byte, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	conn, err := d.Listen(ctx, server.Addr().Is6())
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	defer context.AfterFunc(ctx, func() { conn.Close() })()
	buffer := make([]byte, longestAnswer)
	for ctx.Err() == nil {
		if _, err := conn.WriteToUDPAddrPort(query, server); err != nil {
			return nil, err
		}
		conn.SetReadDeadline(time.Now().Add(askAgain))
		for {
			size, from, err := conn.ReadFromUDPAddrPort(buffer)
			if err != nil {
				if !errors.Is(err, os.ErrDeadlineExceeded) && ctx.Err() == nil {
					return nil, err
				}
				break
			}
			if size > 2 && from == server && string(buffer[:2]) == string(query[:2]) {
				return buffer[:size], nil
			}
		}
	}
	return nil, ctx.Err()
}
