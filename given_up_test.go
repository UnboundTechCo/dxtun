//go:build unix

package dxtun

import (
	"sync/atomic"
	"testing"
	"time"
)

// D7: a proxy takes 150 a second, and 600 apps ask at a time that give up after a
// while. What they left behind holds up nobody: who comes later still gets in.
func TestWhoGaveUpHoldsUpNobody(t *testing.T) {
	if testing.Short() {
		t.Skip("takes some seconds")
	}
	w := newWorld(t, nil)
	w.core.Pause(time.Second / 150)
	const apps = 600
	var number, later atomic.Int32
	began := time.Now()
	inParallel(apps, apps, func(app int) {
		open := []opening{w.phone.TCP, w.phone.UDP}[app%2]
		for came := time.Since(began); came < 2*soon; came = time.Since(began) {
			conn, answered := open.hello(t, int(number.Add(1)))
			if answered && came > soon {
				later.Add(1)
			}
			if conn != nil {
				conn.Close()
			}
		}
	})
	if later := later.Load(); later < 50 {
		t.Errorf("only %d of those that came later got in\n%s", later, w.watched.log())
	}
}
