package tunneltest

import (
	"bytes"
	"math/rand/v2"
	"testing"

	"golang.org/x/sys/windows"
)

// What goes into the wire comes out in its order, whole, however often the ring
// begins anew. What finds no room is lost, and its event is set while packets wait.
func TestWay(t *testing.T) {
	arrived, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(arrived)
	w, r := &way{arrived: arrived}, rand.New(rand.NewPCG(1, 2))
	var waiting [][]byte
	frame, moved, lost := make([]byte, 9000), 0, 0
	for moved < 8*wireBuffer {
		for range r.IntN(300) {
			packet := bytes.Repeat([]byte{byte(r.Uint32())}, 1+r.IntN(len(frame)))
			if w.put(packet) {
				waiting = append(waiting, packet)
			} else {
				lost++
			}
		}
		for range r.IntN(300) {
			event, _ := windows.WaitForSingleObject(arrived, 0)
			size, there := w.take(frame)
			if is := event == windows.WAIT_OBJECT_0; there != (len(waiting) > 0) || is != there {
				t.Fatalf("a packet is there: %v, its event is set: %v, %d wait", there, is, len(waiting))
			}
			if !there {
				break
			}
			if !bytes.Equal(frame[:size], waiting[0]) {
				t.Fatalf("got %d bytes instead of %d, or others", size, len(waiting[0]))
			}
			waiting, moved = waiting[1:], moved+size
		}
	}
	if lost == 0 {
		t.Error("it was never full")
	}
	w.end()
	if w.put([]byte("late")) {
		t.Error("it took a packet after its end")
	}
}
