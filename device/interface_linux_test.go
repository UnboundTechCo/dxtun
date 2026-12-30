package device

import (
	"cmp"
	"os"
	"testing"
	"time"

	"github.com/vishvananda/netlink"
	"golang.org/x/sys/unix"
)

// open makes a real interface.
func open(t *testing.T, name string) (descriptor int, link netlink.Link) {
	t.Helper()
	if os.Getenv("DXTUN_SYSTEM") == "" {
		t.Skip("changes this computer (system/doc.go)")
	}
	descriptor, err := unix.Open("/dev/net/tun", unix.O_RDWR|unix.O_CLOEXEC, 0)
	if err != nil {
		descriptor, err = unix.Open("/dev/tun", unix.O_RDWR|unix.O_CLOEXEC, 0) // Android's
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { unix.Close(descriptor) })
	request, err := unix.NewIfreq(name)
	if err != nil {
		t.Fatal(err)
	}
	request.SetUint16(unix.IFF_TUN | unix.IFF_NO_PI)
	if err := unix.IoctlIfreq(descriptor, unix.TUNSETIFF, request); err != nil {
		t.Fatal(err)
	}
	link, err = netlink.LinkByName(name)
	if err = cmp.Or(err, netlink.LinkSetUp(link)); err != nil {
		t.Fatal(err)
	}
	return descriptor, link
}

// Android switches the interface off when another VPN starts, and the app
// closes the tunnel then. Until it does, packets are lost and nothing ends. An
// interface that the system deletes ends the reading.
func TestARealInterfaceIsTakenAway(t *testing.T) {
	descriptor, link := open(t, "dxtest0")
	device, err := Borrow(descriptor)
	if err != nil {
		t.Fatal(err)
	}
	defer device.Close()
	reading := make(chan error, 1)
	go func() {
		for {
			if _, err := device.Read(frames(4)); err != nil {
				reading <- err
				return
			}
		}
	}()
	ended := func(within time.Duration) error {
		select {
		case err := <-reading:
			return err
		case <-time.After(within):
			return nil
		}
	}
	if err := netlink.LinkSetDown(link); err != nil {
		t.Fatal(err)
	}
	if err := device.Write(make([]byte, Headroom+40)); err == nil {
		t.Error("written to an interface that is switched off")
	}
	if err := ended(100 * time.Millisecond); err != nil {
		t.Errorf("switched off, the reading ended: %v", err)
	}
	if err := netlink.LinkDel(link); err != nil {
		t.Fatal(err)
	}
	if ended(time.Second) == nil {
		t.Error("the interface is deleted, and somebody still waits for its packets")
	}
}
