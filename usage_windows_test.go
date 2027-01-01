package dxtun

import (
	"errors"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// What the system says when no port is left, or nobody listens.
const (
	errNoPorts    = windows.WSAEADDRNOTAVAIL
	errNoListener = windows.WSAECONNREFUSED
)

// portTaken tells whether err says that a port is not free: another program has it,
// or Windows keeps it, as it does with hundreds for virtual machines.
func portTaken(err error) bool {
	return errors.Is(err, windows.WSAEADDRINUSE) || errors.Is(err, windows.WSAEACCES)
}

// atOnce is how many apps are busy in a storm. Windows has 16,384 ports for new
// connections and keeps each for two minutes after its end. With more apps a long
// storm would use them all up, for the other programs of the computer too.
const atOnce = 10

// busy is how much processor time this process used so far.
func busy(t testing.TB) time.Duration {
	t.Helper()
	var created, ended, inSystem, inProgram windows.Filetime
	if err := windows.GetProcessTimes(windows.CurrentProcess(), &created, &ended, &inSystem, &inProgram); err != nil {
		t.Fatal(err)
	}
	const unit = 100 * time.Nanosecond
	spent := func(time windows.Filetime) int64 { return int64(time.HighDateTime)<<32 | int64(time.LowDateTime) }
	return time.Duration(spent(inSystem)+spent(inProgram)) * unit
}

// openFiles is how many files and sockets this process has open. Windows counts
// threads and events among its handles too, which Go keeps for later use.
func openFiles() (count int) {
	const last = 1 << 16 // handles are multiples of 4, the lowest free one first
	for handle := windows.Handle(4); handle < last; handle += 4 {
		if kind, err := windows.GetFileType(handle); err == nil && kind != windows.FILE_TYPE_UNKNOWN {
			count++
		}
	}
	return count
}
