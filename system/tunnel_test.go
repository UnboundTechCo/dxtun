//go:build windows || (linux && !android)

package system

import (
	"fmt"
	"net/netip"
	"testing"

	"github.com/UnboundTechCo/dxtun"
	"github.com/UnboundTechCo/dxtun/adapter"
	"github.com/UnboundTechCo/dxtun/desktop"
	"github.com/UnboundTechCo/dxtun/split"
	"github.com/UnboundTechCo/dxtun/tunneltest"
)

const interfaceName = "dxtunTest"

func TestMain(m *testing.M) { Main(m, map[string]func(){"victim": playVictim}) }

type nameSet map[string]bool

func (n nameSet) Contains(name string) bool { return n[name] }

// openTunnel leads this computer through the proxy at port, all but a program
// and a name.
func openTunnel(port uint16, log func(string)) (*dxtun.Tunnel, error) {
	return desktop.Start(adapter.Options{
		Name: interfaceName, MTU: 9000,
		Addresses: []netip.Prefix{netip.MustParsePrefix("172.18.0.1/30"), netip.MustParsePrefix("fd5b:8f3e:1c27::1/126")},
		DNS:       []netip.Addr{netip.MustParseAddr("172.18.0.2"), netip.MustParseAddr("fd5b:8f3e:1c27::2")},
	}, dxtun.Config{
		Proxy:    netip.AddrPortFrom(netip.AddrFrom4([4]byte{127, 0, 0, 1}), port),
		Resolver: netip.MustParseAddrPort("1.1.1.1:53"),
		Own:      desktop.Programs([]string{OwnProgram}),
		Split: split.Split{
			Mode: split.Exclude, Names: []split.Names{nameSet{ExcludedName: true}},
			Apps: desktop.Programs([]string{ExcludedProgram}),
		},
		Log: log,
	})
}

// open is openTunnel with a core behind it, for a test.
func open(t *testing.T) Tunnel {
	t.Helper()
	core := tunneltest.NewCore(t)
	tunnel, err := openTunnel(uint16(core.Port()), func(message string) { t.Log("the tunnel says:", message) })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { tunnel.Close() })
	if up, ours := adapter.Up(interfaceName); !up || !ours {
		t.Errorf("the interface is there: %v, and known as ours: %v", up, ours)
	}
	return Tunnel{Core: core, Close: func() {
		tunnel.Close()
		if up, _ := adapter.Up(interfaceName); up {
			t.Error("the interface is still there")
		}
	}}
}

// playVictim opens a tunnel without a proxy behind it, and waits to be killed.
func playVictim() {
	if _, err := openTunnel(9, func(string) {}); err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("ready")
	select {}
}
