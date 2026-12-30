//go:build unix

package dxtun

import (
	"strings"
	"sync"
	"testing"

	"github.com/UnboundTechCo/dxtun/tunneltest"
)

// watched is what a tunnel told.
type watched struct {
	access                         sync.Mutex
	connections, asked, answered   int
	ports                          []uint16
	sent, received, udpUp, udpDown int
	logged                         []string
}

func (w *watched) did(what func()) {
	w.access.Lock()
	defer w.access.Unlock()
	what()
}

// counted waits until what was told is right. Bytes are counted once the app has
// them, so a moment after it could go on.
func (w *watched) counted(t *testing.T, right func() bool) {
	t.Helper()
	if !tunneltest.Within(soon, func() (is bool) { w.did(func() { is = right() }); return is }) {
		w.did(func() { t.Errorf("counted %+v", w) })
	}
}

func (w *watched) Connection() (sent, received func(int)) {
	w.did(func() { w.connections++ })
	return func(n int) { w.did(func() { w.sent += n }) }, func(n int) { w.did(func() { w.received += n }) }
}

func (w *watched) Conversation(port uint16) (sent, received func(int)) {
	w.did(func() { w.ports = append(w.ports, port) })
	return func(n int) { w.did(func() { w.udpUp += n }) }, func(n int) { w.did(func() { w.udpDown += n }) }
}

func (w *watched) Lookup(answered bool) {
	w.did(func() {
		w.asked++
		if answered {
			w.answered++
		}
	})
}

func (w *watched) note(message string) { w.did(func() { w.logged = append(w.logged, message) }) }

func (w *watched) log() (lines string) {
	w.did(func() { lines = strings.Join(w.logged, "\n") })
	return lines
}
