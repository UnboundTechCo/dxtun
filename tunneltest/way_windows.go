package tunneltest

import (
	"encoding/binary"
	"sync"

	"golang.org/x/sys/windows"
)

// wireBuffer is how much may be under way on the wire, each way.
const wireBuffer = 1 << 20

// way is one direction of the wire: a ring with the packets that are under way,
// each after its size.
type way struct {
	access      sync.Mutex
	ring        [wireBuffer]byte
	start, used int
	header      [2]byte
	over        bool
	arrived     windows.Handle // an event that is set while packets wait
}

func (w *way) put(packet []byte) (taken bool) {
	w.access.Lock()
	defer w.access.Unlock()
	if w.over || w.used+len(w.header)+len(packet) > len(w.ring) {
		return false
	}
	binary.BigEndian.PutUint16(w.header[:], uint16(len(packet)))
	w.add(w.header[:])
	w.add(packet)
	if w.used == len(w.header)+len(packet) {
		windows.SetEvent(w.arrived)
	}
	return true
}

func (w *way) add(some []byte) {
	end := (w.start + w.used) % len(w.ring)
	copy(w.ring[:], some[copy(w.ring[end:], some):])
	w.used += len(some)
}

// take copies the packet that waits longest to frame.
func (w *way) take(frame []byte) (size int, there bool) {
	w.access.Lock()
	defer w.access.Unlock()
	if w.used == 0 {
		return 0, false
	}
	w.remove(w.header[:], len(w.header))
	size = int(binary.BigEndian.Uint16(w.header[:]))
	w.remove(frame, size)
	if w.used == 0 {
		windows.ResetEvent(w.arrived)
	}
	return min(size, len(frame)), true
}

// remove takes size bytes out, and copies to what fits into it.
func (w *way) remove(to []byte, size int) {
	first := copy(to, w.ring[w.start:min(w.start+size, len(w.ring))])
	copy(to[first:], w.ring[:size-first])
	w.start, w.used = (w.start+size)%len(w.ring), w.used-size
}

// end has it take nothing more, since its event is about to go.
func (w *way) end() {
	w.access.Lock()
	defer w.access.Unlock()
	w.over = true
}

// wait returns once a packet is there, or answers false once ended is set.
func (w *way) wait(ended windows.Handle) bool {
	event, err := windows.WaitForMultipleObjects([]windows.Handle{ended, w.arrived}, false, windows.INFINITE)
	return err == nil && event != windows.WAIT_OBJECT_0
}
