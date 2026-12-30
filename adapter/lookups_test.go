package adapter

import (
	"fmt"
	"net/netip"
	"testing"
)

// E8: the servers of the network are asked, never those that would only pass
// the question on into the tunnel.
func TestServers(t *testing.T) {
	options := Options{DNS: []netip.Addr{netip.MustParseAddr("172.18.0.2"), netip.MustParseAddr("fd5b:8f3e:1c27::2")}}
	for _, test := range []struct{ what, text, want string }{
		{"a router", "# made by hand\nsearch home\nnameserver 192.168.1.1\n", "[192.168.1.1]"},
		{"several", "nameserver 9.9.9.9 # first\n\tnameserver\t2620:fe::fe\nnameserver fe80::1%eth0", "[9.9.9.9 2620:fe::fe fe80::1%eth0]"},
		{"one on this computer", "nameserver 127.0.0.53\noptions edns0 trust-ad\n", "[]"},
		{"the tunnel's", "nameserver 172.18.0.2\nnameserver fd5b:8f3e:1c27::2\nnameserver ::ffff:172.18.0.2", "[]"},
		{"nonsense", "nameserver\nnameserver nobody\nnameservers 1.1.1.1\nnameserver 0.0.0.0\nnameserver ::1", "[]"},
		{"nothing", "", "[]"},
	} {
		if got := fmt.Sprint(options.others(serversIn(test.text))); got != test.want {
			t.Errorf("%s: %s, want %s", test.what, got, test.want)
		}
	}
	if got := options.others([]netip.Addr{{}}); len(got) != 0 {
		t.Errorf("an address that is none: %v", got)
	}
}

// K4: systemd-resolved has to ask for every name over the interface. What an
// older one doesn't know is not needed for that.
func TestResolvedCommands(t *testing.T) {
	needed, rest := resolvedCommands("dxtunTest", []netip.Addr{netip.MustParseAddr("172.18.0.2"), netip.MustParseAddr("fd5b:8f3e:1c27::2")})
	if got := fmt.Sprint(needed); got != "[[dns dxtunTest 172.18.0.2 fd5b:8f3e:1c27::2] [domain dxtunTest ~.]]" {
		t.Errorf("needed: %s", got)
	}
	for _, command := range rest {
		if len(command) != 3 || command[1] != "dxtunTest" {
			t.Errorf("not for our interface: %v", command)
		}
	}
}
