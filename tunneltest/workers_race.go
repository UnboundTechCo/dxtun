//go:build race

package tunneltest

import "runtime"

// Racing tells whether the race detector is on.
const Racing = true

// FewWorkers has make create network stacks with two workers each instead of
// one for every processor, and with one on arm64: with the race detector on,
// gVisor's workers never sleep there, they only try to. The phone and the
// tunnel have a stack each, so a Mac with three processors has one left for
// everything else. With two workers each, a connection took it over a second.
// Tests that use it can't run in parallel: it changes the whole process for a
// moment.
func FewWorkers(make func()) {
	workers := 2
	if runtime.GOARCH == "arm64" {
		workers = 1
	}
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(workers))
	make()
}
