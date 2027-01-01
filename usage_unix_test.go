//go:build unix

package dxtun

import (
	"errors"
	"os"
	"syscall"
	"testing"
	"time"
)

// What the system says when no port is left, or nobody listens.
const (
	errNoPorts    = syscall.EADDRNOTAVAIL
	errNoListener = syscall.ECONNREFUSED
)

// portTaken tells whether err says that another program has a port.
func portTaken(err error) bool { return errors.Is(err, syscall.EADDRINUSE) }

// atOnce is how many apps are busy in a storm.
const atOnce = 24

// busy is how much processor time this process used so far.
func busy(t testing.TB) time.Duration {
	t.Helper()
	var use syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &use); err != nil {
		t.Fatal(err)
	}
	return time.Duration(use.Utime.Nano() + use.Stime.Nano())
}

// openFiles is how many files and sockets this process has open.
func openFiles() int {
	files, _ := os.ReadDir("/dev/fd")
	return len(files)
}

var began = time.Now()

// precise is a clock that is right to the microsecond.
func precise() time.Duration { return time.Since(began) }

// getAhead is for Windows: elsewhere adapter.Options.Ahead does nothing.
func getAhead(testing.TB) bool { return false }
