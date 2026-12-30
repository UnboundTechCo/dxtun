//go:build unix

package dxtun

import (
	"os"
	"syscall"
	"testing"
	"time"
)

// busy is how much processor time this process used so far.
func busy(t testing.TB) time.Duration {
	t.Helper()
	var use syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &use); err != nil {
		t.Fatal(err)
	}
	return time.Duration(use.Utime.Nano() + use.Stime.Nano())
}

// TestMeasure gives the numbers to compare with docs/performance.md:
//
//	DXTUN_MEASURE=1 go test -run TestMeasure -v .
func TestMeasure(t *testing.T) {
	if os.Getenv("DXTUN_MEASURE") == "" {
		t.Skip("DXTUN_MEASURE is not set")
	}
	const during = 3 * time.Second
	for _, mtu := range []int{1500, 4064} {
		w := newWorldOf(t, mtu, nil)
		bytes, goroutines := w.phone.Idle(t, 200, w.phone.TCP)
		t.Logf("MTU %d, 200 idle TCP connections: %.1f MB, %d goroutines", mtu, float64(bytes)/(1<<20), goroutines)
		time.Sleep(time.Second)
		bytes, goroutines = w.phone.Idle(t, 200, w.phone.UDP)
		t.Logf("MTU %d, 200 idle UDP sockets: %.1f MB, %d goroutines", mtu, float64(bytes)/(1<<20), goroutines)
		for _, conns := range []int{1, 8} {
			start := busy(t)
			down := w.phone.Download(t, conns, during)
			middle := busy(t)
			up := w.phone.Upload(t, conns, during)
			t.Logf("MTU %d, %d connections: down %.1f Gbit/s (%.2f s of processor time per Gbit), up %.1f Gbit/s (%.2f s)",
				mtu, conns, down/1000, perGbit(middle-start, down, during), up/1000, perGbit(busy(t)-middle, up, during))
		}
		start := busy(t)
		speed := w.phone.Paced(t, 8, during)
		t.Logf("MTU %d, 8 connections at a mobile network's pace: %.0f Mbit/s, %.2f s of processor time per Gbit",
			mtu, speed, perGbit(busy(t)-start, speed, during))
		w.Close()
	}
}

// perGbit is the processor time that a Gbit took, at speed in Mbit/s.
func perGbit(used time.Duration, speed float64, during time.Duration) float64 {
	return used.Seconds() / (speed / 1000 * during.Seconds())
}
