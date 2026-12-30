//go:build !race

package tunneltest

// Racing tells whether the race detector is on.
const Racing = false

// FewWorkers matters only with the race detector.
func FewWorkers(make func()) { make() }
