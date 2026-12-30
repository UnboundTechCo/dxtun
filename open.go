package dxtun

import (
	"cmp"
	"slices"
	"sync"
	"time"
)

// ending is a connection of an app that can be ended.
type ending interface {
	// Idle is how long nothing moved.
	Idle() time.Duration
	// Cut ends it at once, without waiting for anything.
	Cut()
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
func (o *opened) cut() { cutLongest(1, o) }

// cutLongest ends one in share of all that are in groups, those that were
// silent longest, and tells how many that were.
func cutLongest(share int, groups ...*opened) int {
	type silent struct {
		member ending
		idle   time.Duration
	}
	var all []silent
	for _, group := range groups {
		group.access.Lock()
		for member := range group.members {
			all = append(all, silent{member, member.Idle()})
		}
		group.access.Unlock()
	}
	slices.SortFunc(all, func(a, b silent) int { return cmp.Compare(b.idle, a.idle) })
	all = all[:(len(all)+share-1)/share]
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
