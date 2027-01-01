package adapter

import (
	"fmt"
	"net/netip"
	"slices"
	"sync"

	"golang.org/x/sys/windows"
	"golang.zx2c4.com/wireguard/windows/tunnel/winipcfg"

	"github.com/UnboundTechCo/dxtun/device"
	"github.com/UnboundTechCo/dxtun/rules"
)

// Adapter is the interface, as long as it is open.
type Adapter struct {
	device.Device
	options Options
	id      winipcfg.LUID
	outside *outside
	undo    []func()
	closing sync.Once
}

// Open opens the interface and leads the traffic of the system into it.
func Open(options Options) (*Adapter, error) {
	to := []netip.Prefix{
		netip.PrefixFrom(netip.IPv4Unspecified(), 0), netip.PrefixFrom(netip.IPv6Unspecified(), 0),
	}
	// These are private, so a network may have a way of its own to them (C6).
	for _, page := range rules.BlockPages() {
		to = append(to, netip.PrefixFrom(page, page.BitLen()))
	}
	return open(options, to)
}

// open is Open for what goes to these addresses.
func open(options Options, to []netip.Prefix) (*Adapter, error) {
	a := &Adapter{options: options}
	ready := false
	defer func() {
		if !ready {
			a.Close() // also after a bug (A3)
		}
	}()
	for _, step := range []struct {
		what string
		do   func() error
	}{
		{"open it", a.create},
		{"find the network", a.lookOutside},
		{"set it up", a.configure},
		{"keep lookups inside", a.guardLookups},
		{"get ahead of busy programs", a.getAhead},
		{"take the traffic", func() error { return a.takeTraffic(to) }},
	} {
		if err := step.do(); err != nil {
			return nil, fmt.Errorf("%s: %w", step.what, err)
		}
	}
	flushNames()
	ready = true
	return a, nil
}

// later has Close do undo, before what was to be undone so far.
func (a *Adapter) later(undo func()) { a.undo = append(a.undo, undo) }

// Close leaves the system as it was, and ends Read and Write.
func (a *Adapter) Close() error {
	a.closing.Do(func() {
		for _, undo := range slices.Backward(a.undo) {
			undo()
		}
	})
	return nil
}

func (a *Adapter) create() error {
	opened, err := openSession(a.options.Name)
	if err != nil {
		return err
	}
	a.Device, a.id = opened, winipcfg.LUID(opened.adapter.LUID())
	a.later(func() { opened.Close() })
	return nil
}

func (a *Adapter) families() []winipcfg.AddressFamily {
	if a.options.hasIPv6() {
		return []winipcfg.AddressFamily{windows.AF_INET, windows.AF_INET6}
	}
	return []winipcfg.AddressFamily{windows.AF_INET}
}

func (a *Adapter) configure() error {
	for _, family := range a.families() {
		if err := a.id.SetIPAddressesForFamily(family, a.options.Addresses); err != nil {
			return fmt.Errorf("the addresses: %w", err)
		}
		settings, err := a.id.IPInterface(family)
		if err != nil {
			return err
		}
		// Nobody else is there: no router and none with the same address.
		settings.RouterDiscoveryBehavior = winipcfg.RouterDiscoveryDisabled
		settings.ManagedAddressConfigurationSupported = false
		settings.OtherStatefulConfigurationSupported = false
		settings.DadTransmits = 0
		settings.NLMTU = uint32(a.options.MTU)
		// Of two ways to the same place, the one with the lower number wins.
		settings.UseAutomaticMetric, settings.Metric = false, 0
		if err := settings.Set(); err != nil {
			return fmt.Errorf("the settings: %w", err)
		}
		if err := a.id.SetDNS(family, a.options.DNS, nil); err != nil {
			return fmt.Errorf("the DNS servers: %w", err)
		}
	}
	return nil
}

func (a *Adapter) takeTraffic(to []netip.Prefix) error {
	for _, destination := range to {
		next := netip.IPv4Unspecified()
		if destination.Addr().Is6() {
			if !a.options.hasIPv6() {
				continue
			}
			next = netip.IPv6Unspecified()
		}
		if err := a.id.AddRoute(destination, next, 0); err != nil {
			return err
		}
	}
	return nil
}
