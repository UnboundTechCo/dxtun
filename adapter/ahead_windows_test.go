package adapter

import (
	"testing"

	"golang.org/x/sys/windows"
)

func setPriority(t *testing.T, class uint32) {
	t.Helper()
	if err := windows.SetPriorityClass(windows.CurrentProcess(), class); err != nil {
		t.Fatal(err)
	}
}

func hasPriority(t *testing.T, when string, want uint32) {
	t.Helper()
	if got, err := windows.GetPriorityClass(windows.CurrentProcess()); got != want || err != nil {
		t.Errorf("%s: the priority is %#x, %v; want %#x", when, got, err, want)
	}
}

// K5, A2: the program is ahead as long as one interface wants it, also while one
// closes and the next one opens, and then has the priority from before.
func TestAhead(t *testing.T) {
	setPriority(t, windows.NORMAL_PRIORITY_CLASS)
	wants, wantsToo, doesNot := &Adapter{options: Options{Ahead: true}}, &Adapter{options: Options{Ahead: true}}, &Adapter{}
	doesNot.getAhead()
	hasPriority(t, "nobody wants it", windows.NORMAL_PRIORITY_CLASS)
	wants.getAhead()
	hasPriority(t, "one wants it", windows.ABOVE_NORMAL_PRIORITY_CLASS)
	wantsToo.getAhead()
	wants.Close()
	doesNot.Close()
	hasPriority(t, "another one wants it still", windows.ABOVE_NORMAL_PRIORITY_CLASS)
	wantsToo.Close()
	hasPriority(t, "all are closed", windows.NORMAL_PRIORITY_CLASS)
}

// What the program itself chose stays.
func TestAheadLeavesOthersAlone(t *testing.T) {
	defer setPriority(t, windows.NORMAL_PRIORITY_CLASS)
	setPriority(t, windows.HIGH_PRIORITY_CLASS)
	a := &Adapter{options: Options{Ahead: true}}
	a.getAhead()
	hasPriority(t, "it was high", windows.HIGH_PRIORITY_CLASS)
	a.Close()
	hasPriority(t, "it was high and one closed", windows.HIGH_PRIORITY_CLASS)

	setPriority(t, windows.NORMAL_PRIORITY_CLASS)
	b := &Adapter{options: Options{Ahead: true}}
	b.getAhead()
	setPriority(t, windows.BELOW_NORMAL_PRIORITY_CLASS)
	b.Close()
	hasPriority(t, "the program changed it meanwhile", windows.BELOW_NORMAL_PRIORITY_CLASS)
}
