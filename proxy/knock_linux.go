package proxy

import "time"

const (
	// knocks is how many wait at once until the system lets them in. A phone may
	// let in only so many each second, and it drops the others. The fewer knock
	// then, the surer the first in line gets in first.
	knocks = 8
	// again is how long a knock waits for its answer. The system says nothing
	// when it drops one, and asks again only after a second, then after two more.
	again = 100 * time.Millisecond
)
