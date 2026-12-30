// Package desktop runs a tunnel for all traffic of a Windows or Linux
// computer, on an interface that it opens itself (B6). Everywhere else the app
// opens the interface.
package desktop

import (
	"os"
	"runtime"

	"github.com/UnboundTechCo/dxtun/split"
)

// Programs are programs of this computer, each given by its name, its path or
// the folder that it is in.
func Programs(given []string) *split.Apps {
	return split.NewApps(given, runtime.GOOS == "windows", func(path string) bool {
		info, err := os.Stat(path)
		return err == nil && info.IsDir()
	})
}
