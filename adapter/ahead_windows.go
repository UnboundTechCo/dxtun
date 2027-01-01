package adapter

import (
	"sync"

	"golang.org/x/sys/windows"
)

// priority is the priority of this whole program. Windows knows only one for all
// its threads, and new ones start with it. So interfaces share it, also when one
// closes while the next one opens (A2): the first that wants it higher raises it,
// and the last puts it back.
type priority struct {
	access sync.Mutex
	users  int
	before uint32
}

var thisProgram priority

// getAhead has Windows run this program before others that are busy, until the
// interface is closed (K5). When Windows doesn't let it, all works as without.
func (a *Adapter) getAhead() error {
	if a.options.Ahead {
		thisProgram.raise()
		a.later(thisProgram.lower)
	}
	return nil
}

func (p *priority) raise() {
	p.access.Lock()
	defer p.access.Unlock()
	p.users++
	if p.users > 1 {
		return
	}
	p.before, _ = windows.GetPriorityClass(windows.CurrentProcess())
	switch p.before {
	case windows.NORMAL_PRIORITY_CLASS, windows.BELOW_NORMAL_PRIORITY_CLASS, windows.IDLE_PRIORITY_CLASS:
		// One step is enough, and leaves what is urgent to others.
		windows.SetPriorityClass(windows.CurrentProcess(), windows.ABOVE_NORMAL_PRIORITY_CLASS)
	default:
		p.before = 0 // it has more already, or nobody knows
	}
}

func (p *priority) lower() {
	p.access.Lock()
	defer p.access.Unlock()
	p.users--
	if p.users > 0 || p.before == 0 {
		return
	}
	// Whoever changed it meanwhile knows better.
	if now, err := windows.GetPriorityClass(windows.CurrentProcess()); err == nil && now == windows.ABOVE_NORMAL_PRIORITY_CLASS {
		windows.SetPriorityClass(windows.CurrentProcess(), p.before)
	}
}
