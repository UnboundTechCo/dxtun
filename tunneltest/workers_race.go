//go:build race

package tunneltest

import "runtime"

// Racing tells whether the race detector is on.
const Racing = true

// FewWorkers has make create network stacks with two workers each instead of
// one for every processor. With the race detector on arm64, gVisor's workers
// never sleep, and so many of them leave no time for the test. Tests that use
// it can't run in parallel: it changes the whole process for a moment.
func FewWorkers(make func()) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(2))
	make()
}
