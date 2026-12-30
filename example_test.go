//go:build unix

package dxtun_test

import (
	"errors"
	"log"
	"net/netip"

	"github.com/UnboundTechCo/dxtun"
	"github.com/UnboundTechCo/dxtun/device"
)

// An app on Android, iOS or macOS opens the VPN interface itself and hands over
// its descriptor.
func ExampleStart() {
	var (
		descriptor int                   // of the interface that VpnService or NEPacketTunnelProvider opened
		protect    func(socket int) bool // VpnService.protect; other systems need no Prepare
	)
	opened, err := device.Borrow(descriptor)
	if err != nil {
		log.Fatal(err)
	}
	tunnel, err := dxtun.Start(dxtun.Config{
		Device:   opened,
		MTU:      1500,                                            // as the interface has it
		DNS:      []netip.Addr{netip.MustParseAddr("172.18.0.2")}, // as the interface has it
		Proxy:    netip.MustParseAddrPort("127.0.0.1:1080"),       // where the core listens
		Resolver: netip.MustParseAddrPort("1.1.1.1:53"),           // asked through the proxy
		Prepare: func(_ string, socket uintptr) error {
			if !protect(int(socket)) {
				return errors.New("the system did not let the socket out of the VPN")
			}
			return nil
		},
		Log:     func(message string) { log.Print(message) },
		Crashed: func(cause any, stack []byte) { log.Printf("%v\n%s", cause, stack) },
	})
	if err != nil {
		log.Fatal(err)
	}
	defer tunnel.Close()

	<-tunnel.Done() // it ended by itself: Err says why
	log.Print(tunnel.Err())
}
