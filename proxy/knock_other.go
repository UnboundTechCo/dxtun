//go:build !linux

package proxy

const (
	// knocks is as many as may wait: these systems let one in at once, or say no.
	// Windows needs 2 seconds for a no, and if only a few knocked, a crowd would
	// hear it one after the other.
	knocks = callers
	// again is 0: a knock waits as long as it takes, for the same reason.
	again = 0
)
