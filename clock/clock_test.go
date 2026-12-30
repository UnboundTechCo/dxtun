package clock

import (
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestLast(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		last := Now()
		time.Sleep(3 * time.Second)
		if ago := last.Ago(); ago != 3*time.Second {
			t.Errorf("it was %v ago", ago)
		}
		last.Again()
		time.Sleep(time.Second)
		if ago := last.Ago(); ago != time.Second {
			t.Errorf("the second time was %v ago", ago)
		}
	})
}

// Somebody may set the clock by hours while connections are open. The time that
// Go counts goes on then, as long as nobody takes it out of a time.
func TestSettingTheClockChangesNothing(t *testing.T) {
	last := Now()
	if !strings.Contains(last.start.String(), " m=") {
		t.Errorf("%v goes by the time of day", last.start)
	}
}

func TestAge(t *testing.T) {
	const hour = time.Hour
	for what, then := range map[string]time.Time{
		"awake":  time.Now().Add(-hour),
		"asleep": time.Now().Round(0).Add(-hour), // only the time of day knows
	} {
		if age := Age(then); age < hour || age > hour+time.Minute {
			t.Errorf("%s: %v", what, age)
		}
	}
	if age := Age(time.Now()); age < 0 || age > time.Minute {
		t.Errorf("now: %v", age)
	}
}
