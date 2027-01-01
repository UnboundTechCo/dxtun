//go:build unix

package tunneltest

import (
	"io"
	"os"
	"runtime"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/UnboundTechCo/dxtun/device"
)

// headerSize is what the system puts before every packet: on Apple four
// bytes with the address family, nothing elsewhere.
func headerSize() int {
	if runtime.GOOS == "darwin" || runtime.GOOS == "ios" {
		return 4
	}
	return 0
}

// wireBuffer is how much may be under way on the wire, about what a system
// queues for a VPN interface.
const wireBuffer = 1 << 20

// newWire stands in for the VPN interface: what one end writes as a packet
// the other reads as one. It gives the tunnel's descriptor, as the app would
// hand it over, the phone's end, and what opens the tunnel's.
func newWire(t testing.TB) (tunnel int, phone io.ReadWriter, open func() (device.Device, error)) {
	t.Helper()
	pair, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_DGRAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, end := range pair {
		unix.CloseOnExec(end)
		for _, option := range []int{unix.SO_SNDBUF, unix.SO_RCVBUF} {
			if err := unix.SetsockoptInt(end, unix.SOL_SOCKET, option, wireBuffer); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := unix.SetNonblock(pair[1], true); err != nil {
		t.Fatal(err)
	}
	end := os.NewFile(uintptr(pair[1]), "phone")
	t.Cleanup(func() {
		end.Close()
		unix.Close(pair[0])
	})
	return pair[0], end, func() (device.Device, error) { return device.Borrow(pair[0]) }
}

// family is the address family Apple writes before a packet.
func family(packet []byte) byte {
	if len(packet) > 0 && packet[0]>>4 == 6 {
		return unix.AF_INET6
	}
	return unix.AF_INET
}

// full tells that the wire takes no packet right now, which a real interface
// answers by dropping it.
func full(err error) bool {
	pathError, ok := err.(*os.PathError)
	return ok && (pathError.Err == unix.ENOBUFS || pathError.Err == unix.EAGAIN)
}
