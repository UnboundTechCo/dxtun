package proxy

import (
	"context"
	"errors"
	"net"
	"os"
	"time"
)

// knock opens a connection to the proxy, and begins anew each time that its
// patience is over.
func (p *Proxy) knock(ctx context.Context) (net.Conn, error) {
	// The proxy is on this device: a keepalive would only wake it up.
	dialer := net.Dialer{KeepAlive: -1, Timeout: p.patience()}
	for {
		conn, err := dialer.DialContext(ctx, "tcp", p.Address.String())
		late := errors.Is(err, os.ErrDeadlineExceeded) || errors.Is(err, context.DeadlineExceeded)
		if !late || ctx.Err() != nil {
			return conn, err
		}
	}
}

// patience is how long a knock waits for its answer, or 0 for as long as it
// takes. Should the proxy be on another device after all, the way there may take
// longer than again.
func (p *Proxy) patience() time.Duration {
	if p.Address.Addr().IsLoopback() {
		return again
	}
	return 0
}
