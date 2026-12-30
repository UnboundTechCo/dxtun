//go:build unix

package dxtun

import (
	"errors"
	"net/netip"
	"os"
	"runtime"
	"strings"
	"testing"

	"github.com/UnboundTechCo/dxtun/device"
	"github.com/UnboundTechCo/dxtun/tunneltest"
)

// A3: a bug that keeps the tunnel from starting is told like any other, and
// leaves nothing behind. The core then starts something else on the interface,
// so nobody may read it any more (B5).
func TestABugWhileItStarts(t *testing.T) {
	phone := tunneltest.NewPhone(t, 1500)
	borrowed, err := device.Borrow(phone.Descriptor)
	if err != nil {
		t.Fatal(err)
	}
	before := runtime.NumGoroutine()
	var causes []any
	config := Config{
		Device: borrowed, MTU: 1500,
		Proxy: netip.MustParseAddrPort("127.0.0.1:9"), Resolver: netip.MustParseAddrPort("1.1.1.1:53"),
		Crashed: func(cause any, stack []byte) {
			causes = append(causes, cause)
			if !strings.Contains(string(stack), "tunnel.go") {
				t.Errorf("the stack doesn't show where:\n%s", stack)
			}
		},
	}
	if err := config.complete(); err != nil {
		t.Fatal(err)
	}
	tunnel := newTunnel(config)
	tunnel.limits.lookups = -1 // no channel can be made with that
	if err := tunnel.start(); !errors.Is(err, ErrBug) {
		t.Errorf("start: %v, want ErrBug", err)
	}
	if len(causes) != 1 {
		t.Errorf("told of %v, want one bug", causes)
	}
	gone(t, borrowed, before)
}

// What can't start is an error, and nothing of it is left either: without a
// proxy it ends before anything runs, and with an MTU that isn't allowed (B3)
// after the rest is there.
func TestWhatCannotStart(t *testing.T) {
	proxy, resolver := netip.MustParseAddrPort("127.0.0.1:9"), netip.MustParseAddrPort("1.1.1.1:53")
	for name, config := range map[string]Config{
		"no proxy":    {MTU: 1500, Resolver: resolver},
		"a small MTU": {MTU: 1000, Resolver: resolver, Proxy: proxy},
	} {
		phone := tunneltest.NewPhone(t, 1500)
		borrowed, err := device.Borrow(phone.Descriptor)
		if err != nil {
			t.Fatal(err)
		}
		before := runtime.NumGoroutine()
		config.Device = borrowed
		if _, err := Start(config); err == nil || errors.Is(err, ErrBug) {
			t.Errorf("%s: %v", name, err)
		}
		gone(t, borrowed, before)
	}
}

// gone checks that a tunnel that didn't start left nothing behind.
func gone(t *testing.T, borrowed device.Device, before int) {
	t.Helper()
	if err := borrowed.Write(make([]byte, 100)); !errors.Is(err, os.ErrClosed) {
		t.Errorf("the interface is still open: %v", err)
	}
	if !tunneltest.Within(soon, func() bool { return runtime.NumGoroutine() <= before }) {
		t.Errorf("%d goroutines, %d before\n%s", runtime.NumGoroutine(), before, stacks())
	}
}
