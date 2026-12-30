//go:build unix

package dxtun

import (
	"fmt"
	"os"
	"runtime"
	"time"

	"github.com/UnboundTechCo/dxtun/tunneltest"
)

// rest is what a tunnel holds while nobody uses it.
type rest struct {
	memory            int64
	goroutines, files int
}

func (r rest) String() string {
	return fmt.Sprintf("%.1f MB, %d goroutines, %d files", float64(r.memory)/(1<<20), r.goroutines, r.files)
}

func (s *storm) leftBehind() rest {
	s.calm(true)
	s.Reset()
	if !tunneltest.Within(soon, func() bool { return s.flows.count()+s.talks.opened.count() == 0 }) {
		s.t.Errorf("%d connections and %d UDP sockets are still open", s.flows.count(), s.talks.opened.count())
	}
	time.Sleep(2 * time.Second) // until the apps' system forgot them too
	return rest{memory: tunneltest.Memory(), goroutines: runtime.NumGoroutine(), files: openFiles()}
}

// openFiles is how many files and sockets this process has open.
func openFiles() int {
	files, _ := os.ReadDir("/dev/fd")
	return len(files)
}
