//go:build unix

package device

import (
	"bytes"
	"errors"
	"os"
	"runtime"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func pair(t *testing.T) (app int, system *os.File) {
	t.Helper()
	kind := unix.SOCK_DGRAM
	if runtime.GOOS != "darwin" {
		kind = unix.SOCK_SEQPACKET // only this tells of the other end's close there, and Mac has none
	}
	ends, err := unix.Socketpair(unix.AF_UNIX, kind, 0)
	if err != nil {
		t.Fatal(err)
	}
	unix.SetNonblock(ends[1], true)
	system = os.NewFile(uintptr(ends[1]), "system")
	t.Cleanup(func() {
		system.Close()
		unix.Close(ends[0])
	})
	return ends[0], system
}

func framed(family byte, packet []byte) []byte {
	if runtime.GOOS == "darwin" {
		return append([]byte{0, 0, 0, family}, packet...)
	}
	return packet
}

func frames(count int) [][]byte {
	made := make([][]byte, count)
	for i := range made {
		made[i] = make([]byte, 100)
	}
	return made
}

// What waits is read together, and what does not fit in comes next.
func TestPacketsAreReadTogether(t *testing.T) {
	app, system := pair(t)
	device, err := Borrow(app)
	if err != nil {
		t.Fatal(err)
	}
	defer device.Close()
	for i := range 5 {
		system.Write(framed(unix.AF_INET, []byte{0x45, byte(i)}))
	}
	next := byte(0)
	for _, want := range []int{3, 2} {
		packets, err := device.Read(frames(3))
		if err != nil || len(packets) != want {
			t.Fatalf("read %d packets, %v; want %d", len(packets), err, want)
		}
		for _, packet := range packets {
			if !bytes.Equal(packet, []byte{0x45, next}) {
				t.Errorf("packet %d is %v", next, packet)
			}
			next++
		}
	}
}

// An interface that is gone is an error, not a wait without end.
func TestTheInterfaceIsGone(t *testing.T) {
	app, system := pair(t)
	device, err := Borrow(app)
	if err != nil {
		t.Fatal(err)
	}
	defer device.Close()
	system.Close()
	if packets, err := device.Read(frames(1)); err == nil {
		t.Errorf("read %v", packets)
	}
}

// B2: Apple's four bytes are taken off when reading and put on when writing.
func TestPacketsPassWithTheSystemsHeader(t *testing.T) {
	app, system := pair(t)
	device, err := Borrow(app)
	if err != nil {
		t.Fatal(err)
	}
	defer device.Close()
	for _, test := range []struct {
		family byte
		packet []byte
	}{
		{unix.AF_INET, []byte{0x45, 1, 2, 3}},
		{unix.AF_INET6, []byte{0x60, 4, 5, 6}},
	} {
		if _, err := system.Write(framed(test.family, test.packet)); err != nil {
			t.Fatal(err)
		}
		packets, err := device.Read(frames(3))
		if err != nil || len(packets) != 1 || !bytes.Equal(packets[0], test.packet) {
			t.Errorf("read %v, %v; want %v", packets, err, test.packet)
		}
		if err := device.Write(append(make([]byte, Headroom), test.packet...)); err != nil {
			t.Fatal(err)
		}
		read := make([]byte, 100)
		size, err := system.Read(read)
		if err != nil || !bytes.Equal(read[:size], framed(test.family, test.packet)) {
			t.Errorf("the system got %v, %v", read[:size], err)
		}
	}
}

// B1, B5: Close wakes the reader, waits for it, and leaves the app's own
// descriptor and the packets on it alone.
func TestCloseLeavesNoReaderBehind(t *testing.T) {
	app, system := pair(t)
	device, err := Borrow(app)
	if err != nil {
		t.Fatal(err)
	}
	reading := make(chan error, 1)
	go func() {
		_, err := device.Read(frames(1))
		reading <- err
	}()
	time.Sleep(20 * time.Millisecond)
	if err := device.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-reading:
		if !errors.Is(err, os.ErrClosed) {
			t.Errorf("Read ended with %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Close left a reader behind")
	}
	if err := device.Write([]byte{0, 0, 0, 0, 0x45}); !errors.Is(err, os.ErrClosed) {
		t.Errorf("Write after Close: %v", err)
	}
	if err := device.Close(); err != nil {
		t.Errorf("closing twice: %v", err)
	}

	system.Write(framed(unix.AF_INET, []byte{0x45, 9}))
	next, err := Borrow(app)
	if err != nil {
		t.Fatal(err)
	}
	defer next.Close()
	if packets, err := next.Read(frames(1)); err != nil || !bytes.Equal(packets[0], []byte{0x45, 9}) {
		t.Errorf("the next tunnel read %v, %v", packets, err)
	}
}

// A packet the system has no room for is dropped, not an error that ends the
// tunnel.
func TestAFullSystemDropsPackets(t *testing.T) {
	app, _ := pair(t)
	device, err := Borrow(app)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "darwin" {
		t.Skip("elsewhere a socket pair waits instead of refusing")
	}
	defer device.Close()
	for range 2000 {
		if err := device.Write(make([]byte, 1000)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestBorrowRefusesWhatIsNoDescriptor(t *testing.T) {
	for _, fd := range []int{-1, 1 << 20} {
		if _, err := Borrow(fd); err == nil {
			t.Errorf("Borrow(%d) succeeded", fd)
		}
	}
}
