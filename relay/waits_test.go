package relay

import (
	"io"
	"testing"
	"time"
)

// An app waits from what it says until it has all that was said to it.
func TestWaits(t *testing.T) {
	r := start(t, time.Minute, nil)
	wait := func(waits bool, when string) {
		t.Helper()
		for started := time.Now(); r.flow.Waits() != waits; time.Sleep(time.Millisecond) {
			if time.Since(started) > time.Second {
				t.Fatalf("%s the app waits: %v", when, !waits)
			}
		}
	}
	wait(true, "at first")
	r.app.Write([]byte("hello"))
	r.server.Read(make([]byte, 10))
	r.server.Write([]byte("hello yourself"))
	r.app.Read(make([]byte, 20))
	wait(false, "with its answer")
	r.app.Write([]byte("and"))
	wait(true, "after the next question")
	r.server.Write([]byte("that"))
	r.app.Read(make([]byte, 20))
	wait(false, "with the next answer")
	r.server.SetWriteDeadline(time.Now().Add(100 * time.Millisecond))
	r.server.Write(make([]byte, 16<<20))
	wait(true, "with a lot still to take")
}

// It also waits while the rest of a TLS record is still to come.
func TestWaitsForTheRest(t *testing.T) {
	r := start(t, time.Minute, nil)
	answer := record(23, 1000)
	for _, some := range [][]byte{answer[:3], answer[3:500], answer[500:]} {
		r.server.Write(some)
		if _, err := io.ReadFull(r.app, make([]byte, len(some))); err != nil {
			t.Fatal(err)
		}
		time.Sleep(20 * time.Millisecond)
		if waits, whole := r.flow.Waits(), len(some) == 505; waits == whole {
			t.Errorf("after %d bytes more the app waits: %v", len(some), waits)
		}
	}
}
