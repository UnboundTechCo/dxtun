package adapter

import (
	"net/netip"
	"testing"

	"github.com/UnboundTechCo/dxtun/owner"
)

// C1, F2: answers to our own sockets pass a strict firewall.
func TestMarks(t *testing.T) {
	got := marks("dxtunTest", []owner.Connection{
		{Source: netip.MustParseAddrPort("192.168.1.5:40000"), Destination: netip.MustParseAddrPort("203.0.113.7:443")},
		{Source: netip.MustParseAddrPort("[fe80::5%eth0]:40001"), Destination: netip.MustParseAddrPort("[2001:db8::7]:853")},
	})
	const want = `add table inet dxtunTest
delete table inet dxtunTest
table inet dxtunTest {
	chain arriving {
		type filter hook prerouting priority -150; policy accept;
		socket mark 0xdef meta mark set 0xdef
		ip saddr 203.0.113.7 tcp sport 443 ip daddr 192.168.1.5 tcp dport 40000 meta mark set 0xdef
		ip6 saddr 2001:db8::7 tcp sport 853 ip6 daddr fe80::5 tcp dport 40001 meta mark set 0xdef
	}
}
`
	if got != want {
		t.Errorf("got\n%s", got)
	}
}
