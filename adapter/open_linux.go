//go:build linux && !android

package adapter

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"sync"

	"github.com/vishvananda/netlink"
	"golang.org/x/sys/unix"

	"github.com/UnboundTechCo/dxtun/device"
)

// Adapter is the interface, as long as it is open.
type Adapter struct {
	device.Device
	options Options
	link    netlink.Link
	undo    []func()
	closing sync.Once
}

// Open opens the interface and leads the traffic of the system into it.
func Open(options Options) (*Adapter, error) {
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
		{"look at the kernel", checkKernel},
		{"open it", a.create},
		{"set it up", a.configure},
		{"let answers in", a.letAnswersIn},
		{"take the lookups", a.takeLookups},
		{"take the traffic", a.takeTraffic},
	} {
		if err := step.do(); err != nil {
			return nil, fmt.Errorf("%s: %w", step.what, err)
		}
	}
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

var errOldKernel = errors.New("it is older than 4.17")

func checkKernel() error {
	var system unix.Utsname
	if err := unix.Uname(&system); err != nil {
		return err
	}
	if !knowsPorts(unix.ByteSliceToString(system.Release[:])) {
		return errOldKernel
	}
	return nil
}

// create opens an interface that is gone, with its addresses and routes, as
// soon as nobody has its descriptor any more.
func (a *Adapter) create() error {
	descriptor, err := unix.Open("/dev/net/tun", unix.O_RDWR|unix.O_CLOEXEC, 0)
	if err != nil {
		return err
	}
	defer unix.Close(descriptor) // the device has its own
	request, err := unix.NewIfreq(a.options.Name)
	if err != nil {
		return err
	}
	request.SetUint16(unix.IFF_TUN | unix.IFF_NO_PI)
	if err := unix.IoctlIfreq(descriptor, unix.TUNSETIFF, request); err != nil {
		return err
	}
	opened, err := device.Borrow(descriptor)
	if err != nil {
		return err
	}
	a.Device = opened
	a.later(func() { opened.Close() })
	return nil
}

func (a *Adapter) configure() error {
	link, err := netlink.LinkByName(a.options.Name)
	if err != nil {
		return err
	}
	a.link = link
	netlink.LinkSetAlias(link, sign) // the tunnel works without it too
	if err := netlink.LinkSetMTU(link, a.options.MTU); err != nil {
		return err
	}
	for _, address := range a.options.Addresses {
		// Nobody else is there who could have the same address.
		if err := netlink.AddrAdd(link, &netlink.Addr{IPNet: ipNet(address), Flags: unix.IFA_F_NODAD}); err != nil {
			return err
		}
	}
	return netlink.LinkSetUp(link)
}

// ipNet is prefix in the older form, which netlink takes.
func ipNet(prefix netip.Prefix) *net.IPNet {
	address := prefix.Addr()
	return &net.IPNet{IP: net.IP(address.AsSlice()), Mask: net.CIDRMask(prefix.Bits(), address.BitLen())}
}
