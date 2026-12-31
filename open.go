package dxtun

import (
	"cmp"
	"math"
	"slices"
	"sync"
	"time"

	"github.com/UnboundTechCo/dxtun/rules"
)

// ending is a connection of an app that can be ended.
type ending interface {
	// Idle is how long nothing moved.
	Idle() time.Duration
	// Waits tells whether the app waits for an answer.
	Waits() bool
	// Cut ends it at once, without waiting for anything.
	Cut()
}

// outside is a connection that goes direct, so a reset leaves it open (H2).
type outside struct{ ending }

func memberOf(open ending, way rules.Way) ending {
	if way == rules.Direct {
		return outside{open}
	}
	return open
}

// opened are the connections of one kind that are open.
type opened struct {
	most int

	access  sync.Mutex
	members map[ending]struct{}
}

func newOpened(most int) *opened {
	return &opened{most: most, members: map[ending]struct{}{}}
}

// add notes one more. When there are too many, the one that was silent
// longest ends.
func (o *opened) add(member ending) {
	o.access.Lock()
	var longest ending
	if len(o.members) >= o.most {
		silent := time.Duration(-1)
		for other := range o.members {
			if idle := other.Idle(); idle > silent {
				longest, silent = other, idle
			}
		}
		delete(o.members, longest)
	}
	o.members[member] = struct{}{}
	o.access.Unlock()
	if longest != nil {
		longest.Cut()
	}
}

func (o *opened) remove(member ending) {
	o.access.Lock()
	defer o.access.Unlock()
	delete(o.members, member)
}

// cut ends all of them.
func (o *opened) cut() { cutLongest(math.MaxInt, 0, 0, o) }

// cutProxied ends those that go through the proxy.
func (o *opened) cutProxied() {
	var proxied []ending
	o.access.Lock()
	for member := range o.members {
		if _, direct := member.(outside); !direct {
			proxied = append(proxied, member)
		}
	}
	o.access.Unlock()
	for _, member := range proxied {
		member.Cut()
	}
}

// cutLongest ends up to count of all that are in groups, those that were silent
// longest and at least for so long, or for grace longer if their app waits for
// an answer. It tells how many that were.
func cutLongest(count int, atLeast, grace time.Duration, groups ...*opened) int {
	type silent struct {
		member ending
		idle   time.Duration
	}
	var all []silent
	for _, group := range groups {
		group.access.Lock()
		for member := range group.members {
			idle := member.Idle()
			if idle >= atLeast+grace || idle >= atLeast && !member.Waits() {
				all = append(all, silent{member, idle})
			}
		}
		group.access.Unlock()
	}
	slices.SortFunc(all, func(a, b silent) int { return cmp.Compare(b.idle, a.idle) })
	all = all[:min(count, len(all))]
	for _, one := range all {
		one.member.Cut()
	}
	return len(all)
}

func (o *opened) count() int {
	o.access.Lock()
	defer o.access.Unlock()
	return len(o.members)
}
