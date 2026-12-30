//go:build unix

package dxtun

import (
	"net"
	"net/netip"
	"testing"
)

func TestIncompleteConfig(t *testing.T) {
	proxy := netip.MustParseAddrPort("127.0.0.1:1")
	for _, config := range []Config{{}, {Device: closed{}}, {Device: closed{}, Proxy: proxy}, {Device: closed{}, Proxy: proxy, Resolver: proxy, MTU: 100}} {
		if tunnel, err := Start(config); err == nil {
			tunnel.Close()
			t.Errorf("started with %+v", config)
		}
	}
}

type closed struct{}

func (closed) Read([][]byte) ([][]byte, error) { return nil, net.ErrClosed }
func (closed) Write([]byte) error              { return net.ErrClosed }
func (closed) Close() error                    { return nil }
