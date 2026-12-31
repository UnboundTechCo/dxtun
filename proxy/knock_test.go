package proxy

import (
	"net/netip"
	"testing"
	"time"
)

// D8: a proxy on another device has the time that its answer needs.
func TestAProxyElsewhereHasItsTime(t *testing.T) {
	for address, want := range map[string]time.Duration{
		"127.0.0.1:1080": again,
		"[::1]:1080":     again,
		"192.0.2.1:1080": 0,
	} {
		proxy := &Proxy{Address: netip.MustParseAddrPort(address)}
		if got := proxy.patience(); got != want {
			t.Errorf("%s: %v, not %v", address, got, want)
		}
	}
}
