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
	return m
}

// isShort tells whether something has to be done. The core still holds its part
// of the connections that were just ended, so for a while less is enough.
func (m *memory) isShort() bool {
	left := m.tunnel.config.Left()
	if time.Since(m.start) < time.Duration(m.ended.Load())+letGo {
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
// of the connections, those that were idle longest.
func (m *memory) relieve() {
	t := m.tunnel
	debug.FreeOSMemory()
	if m.isShort() {
		open := t.flows.count() + t.talks.opened.count()
		ended := cutLongest(4, t.flows, t.talks.opened)
		m.ended.Store(int64(time.Since(m.start)))
		debug.FreeOSMemory()
		t.journal.warn(fmt.Sprintf("memory ran short: ended %d of %d connections", ended, open))
	}
	m.rest(restAfter)
}
