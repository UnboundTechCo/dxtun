//go:build linux && !android

package owner

import (
	"net/netip"
	"slices"
	"sync"
)

// Finder finds programs. It remembers which had connections lately, since
// most new ones are of the same few.
type Finder struct {
	access sync.Mutex
	recent []int // processes, the last one found first
}

// mostRecent is how many processes are remembered.
const mostRecent = 32

// New makes a Finder.
func New() *Finder { return &Finder{} }

// Find gives the path of the program that has a connection of network "tcp" or
// "udp", or "" when there is none on this computer, or not any more.
func (f *Finder) Find(network string, source, destination netip.AddrPort) string {
	found, err := socketOf(network, source, destination)
	if err != nil || found.inode == 0 {
		return ""
	}
	f.access.Lock()
	recent := slices.Clone(f.recent)
	f.access.Unlock()
	name := nameOf(found.inode)
	process := first(recent, name)
	if process == 0 {
		// Those of the user who opened it, and then all others: a program may
		// have changed its user since.
		theirs, others := all(), []int(nil)
		theirs = slices.DeleteFunc(theirs, func(process int) bool {
			other := user(process) != found.user
			if other {
				others = append(others, process)
			}
			return other
		})
		if process = first(theirs, name); process == 0 {
			process = first(others, name)
		}
	}
	if process == 0 {
		return ""
	}
	f.remember(process)
	return program(process)
}

// first is the first of processes that has the socket name open, or 0.
func first(processes []int, name string) int {
	for _, process := range processes {
		if slices.Contains(open(process), name) {
			return process
		}
	}
	return 0
}

func (f *Finder) remember(process int) {
	f.access.Lock()
	defer f.access.Unlock()
	rest := slices.DeleteFunc(f.recent, func(other int) bool { return other == process })
	f.recent = slices.Insert(rest, 0, process)
	f.recent = f.recent[:min(len(f.recent), mostRecent)]
}
