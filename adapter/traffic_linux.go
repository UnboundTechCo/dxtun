//go:build linux && !android

package adapter

import (
	"cmp"
	"net/netip"
	"slices"

	"github.com/vishvananda/netlink"
	"golang.org/x/sys/unix"
)

const (
	// firstRule is where our rules start: before those of the system.
	firstRule = 8000
	// origin says of a rule that it is ours, also when a process that was
	// killed left it behind.
	origin = 0xdf

	// nop is the kernel's FR_ACT_NOP: a rule that does nothing.
	nop = 3
)

// Prepare takes a socket out of the tunnel: it goes the ways of the network.
func (a *Adapter) Prepare(_ string, descriptor uintptr) error {
	return unix.SetsockoptInt(int(descriptor), unix.SOL_SOCKET, unix.SO_MARK, ours)
}

// OnMove never calls moved: sockets outside the tunnel go the ways of the
// network, also when it is another one now.
func (a *Adapter) OnMove(moved func()) {}

// takeTraffic leads the traffic of the system into the interface.
func (a *Adapter) takeTraffic() error {
	if err := a.takeFamily(unix.AF_INET, netip.IPv4Unspecified()); err != nil || !a.options.hasIPv6() {
		return err
	}
	return a.takeFamily(unix.AF_INET6, netip.IPv6Unspecified())
}

func (a *Adapter) takeFamily(family int, unspecified netip.Addr) error {
	if err := forget(family); err != nil {
		return err
	}
	everything := &netlink.Route{
		LinkIndex: a.link.Attrs().Index, Table: ours, Scope: unix.RT_SCOPE_LINK,
		Dst: ipNet(netip.PrefixFrom(unspecified, 0)),
	}
	if err := netlink.RouteAdd(everything); err != nil {
		return err
	}
	a.later(func() { forget(family) })
	rules := rulesFor(family == unix.AF_INET6, a.options.Keep)
	last := len(rules) - 1
	add := func(i int) error {
		return netlink.RuleAdd(rules[i].netlink(family, firstRule+i, firstRule+last))
	}
	// The last one comes first: others lead to it. The one that takes all the
	// rest comes at the end.
	if err := add(last); err != nil {
		return err
	}
	for i := range last {
		if err := add(i); err != nil {
			return err
		}
	}
	return nil
}

func (r rule) netlink(family, priority, last int) *netlink.Rule {
	out := netlink.NewRule()
	out.Family, out.Priority, out.Protocol = family, priority, origin
	switch r.action {
	case tunnel:
		out.Table = ours
	case network:
		out.Table = unix.RT_TABLE_MAIN
	case neighbors:
		out.Table, out.SuppressPrefixlen = unix.RT_TABLE_MAIN, 0
	case skip:
		out.Goto = last
	case end:
		out.Type = nop
	}
	if r.marked {
		out.Mark = ours
	}
	if r.port != 0 {
		out.IPProto, out.Dport = r.protocol, netlink.NewRulePortRange(r.port, r.port)
	}
	if r.to.IsValid() {
		out.Dst = ipNet(r.to)
	}
	if r.from.IsValid() {
		out.Src = ipNet(netip.PrefixFrom(r.from.Addr(), r.from.Addr().BitLen()))
		out.Sport = netlink.NewRulePortRange(r.from.Port(), r.from.Port())
	}
	return out
}

// forget removes our rules. The two that keep our own sockets out of the tunnel
// go last, or these would end up in it meanwhile.
func forget(family int) error {
	all, err := netlink.RuleList(family)
	if err != nil {
		return err
	}
	own := slices.DeleteFunc(all, func(rule netlink.Rule) bool { return rule.Protocol != origin })
	slices.SortStableFunc(own, func(a, b netlink.Rule) int { return cmp.Compare(removal(a), removal(b)) })
	for i := range own {
		if err := netlink.RuleDel(&own[i]); err != nil {
			return err
		}
	}
	return nil
}

// removal is the turn in which a rule is removed.
func removal(rule netlink.Rule) int {
	switch {
	case rule.Goto >= 0:
		return 1
	case rule.Table == unix.RT_TABLE_UNSPEC:
		return 2 // the one that it leads to
	}
	return 0
}
