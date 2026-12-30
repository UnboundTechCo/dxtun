package dxtun

import (
	"testing"
	"testing/synctest"
	"time"
)

// I3: a storm of warnings doesn't fill the log, and it says how many are missing.
func TestTheLogStaysShort(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var lines []string
		j := &journal{write: func(line string) { lines = append(lines, line) }}
		for range 2 {
			for range mostLines + 5 {
				j.warn("again")
			}
			time.Sleep(eachTime)
		}
		if len(lines) != 2*mostLines+1 || lines[mostLines] != "5 warnings were left out" {
			t.Errorf("%d lines: %q", len(lines), lines)
		}
	})
}

// A log that hangs holds up nobody who has nothing to write.
func TestASlowLog(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		hangs := make(chan struct{})
		j := &journal{write: func(string) { <-hangs }}
		for range mostLines {
			go j.warn("again")
		}
		synctest.Wait()
		j.warn("one too many")
		close(hangs)
	})
}
