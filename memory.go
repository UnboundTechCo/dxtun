package dxtun

import (
	"fmt"
	"math"
	"runtime/debug"
	"sync/atomic"
	"time"

	"github.com/UnboundTechCo/dxtun/device"
)

// memory sees to it that the system doesn't end the process for the memory it
// takes (J1). It looks when packets come: without them nothing grows, and an
// idle phone is left asleep.
type memory struct {
	device.Device
	room
	tunnel *Tunnel
	start  time.Time
	again  atomic.Int64 // when to look again, in nanoseconds after start
	ended  atomic.Int64 // when connections were ended for it last, likewise
}

// watchMemory gives from, watching the memory if it has a limit.
func (t *Tunnel) watchMemory(from device.Device) device.Device {
	if t.config.Left == nil {
		return from
	}
	m := &memory{Device: from, tunnel: t, start: time.Now()}
	m.ended.Store(-int64(letGo))
	t.memory = m
	return m
}

// sinceEnded is how long ago connections were ended for the memory.
func (m *memory) sinceEnded() time.Duration {
	return time.Since(m.start) - time.Duration(m.ended.Load())
}

// endQuarter ends a quarter of the connections and at least so many, those that
// cutLongest picks. It tells how many that were.
func (m *memory) endQuarter(count int, atLeast, grace time.Duration) (ended int) {
	t := m.tunnel
	open := t.flows.count() + t.talks.opened.count()
	ended = cutLongest(max(count, (open+3)/4), atLeast, grace, t.flows, t.talks.opened)
	m.coming.Store(int64(ended))
	if ended > 0 {
		m.ended.Store(int64(time.Since(m.start)))
		// Others wait for this, and nobody waits for a slow log.
		t.tasks.Go(func() {
			t.journal.warn(fmt.Sprintf("memory ran short: ended %d of %d connections", ended, open))
		})
	}
	return ended
}

// isShort tells whether something has to be done. The core still holds its part
// of the connections that were just ended, so for a while less is enough.
func (m *memory) isShort() bool {
	left := m.tunnel.config.Left()
	if m.sinceEnded() < letGo {
		return left < scarce/2
	}
	return left < scarce
}

// rest has nobody look for a while.
func (m *memory) rest(during time.Duration) { m.again.Store(int64(time.Since(m.start) + during)) }

func (m *memory) Read(frames [][]byte) ([][]byte, error) {
	packets, err := m.Device.Read(frames)
	if int64(time.Since(m.start)) >= m.again.Load() {
		m.rest(lookEach)
		if m.isShort() {
			m.again.Store(math.MaxInt64) // until relieve is done
			m.tunnel.tasks.Go(m.relieve)
		}
	}
	return packets, err
}

// relieve gives back what nobody uses. If that is not enough, it ends a quarter
// of the connections, those that were idle longest. Only when hardly anything is
// left it also ends such that somebody needs.
func (m *memory) relieve() {
	m.access.Lock() // makeRoom does the same, and only one of them has to
	defer m.access.Unlock()
	m.giveBack(true)
	if m.isShort() {
		atLeast, grace := finished, patience
		if m.tunnel.config.Left() < scarce/2 {
			atLeast, grace = 0, 0
		}
		if m.endQuarter(0, atLeast, grace) > 0 {
			debug.FreeOSMemory()
		}
	}
	m.rest(restAfter)
}
