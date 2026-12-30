//go:build linux && !android

package adapter

import (
	"bytes"
	"net"
	"net/netip"
	"os"
	"testing"
	"time"

	"github.com/UnboundTechCo/dxtun/device"
)

// K4: a systemd-resolved that runs asks over the interface. Only lookups are
// led into it here, so the computer stays connected.
func TestResolved(t *testing.T) {
	if os.Getenv("DXTUN_SYSTEM") == "" {
		t.Skip("changes the network of the computer")
	}
	if !resolvedRuns(t.Context()) {
		t.Skip("no systemd-resolved here")
	}
	const mtu = 1500
	// Addresses that nobody uses (RFC 2544): this one is opened beside the networks
	// of the computer, and private ones may be Docker's.
	a := &Adapter{options: Options{
		Name: "dxtunTest", MTU: mtu,
		Addresses: []netip.Prefix{netip.MustParsePrefix("198.18.77.1/30")}, DNS: []netip.Addr{netip.MustParseAddr("198.18.77.2")},
	}}
	defer a.Close()
	for _, step := range []func() error{checkKernel, a.create, a.configure, a.takeLookups} {
		if err := step(); err != nil {
			t.Fatal(err)
		}
	}
	go net.DefaultResolver.LookupHost(t.Context(), "dxtun.example.org.")
	time.AfterFunc(5*time.Second, func() { a.Close() })
	for frames := [][]byte{make([]byte, device.Headroom+mtu)}; ; {
		packets, err := a.Read(frames)
		if err != nil {
			t.Fatalf("no lookup came: %v", err)
		}
		for _, packet := range packets {
			if bytes.Contains(packet, []byte("\x05dxtun\x07example\x03org\x00")) {
				return
			}
		}
	}
}
