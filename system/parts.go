//go:build windows || (linux && !android)

package system

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/UnboundTechCo/dxtun/tunneltest"
)

const (
	// OwnProgram is what the core's programs are called.
	OwnProgram = "vpncore"
	// ExcludedProgram and ExcludedName are what the split of a tunnel under
	// test sends direct.
	ExcludedProgram = "game"
	ExcludedName    = "home.example"
)

// Tunnel is a tunnel under test.
type Tunnel struct {
	// Core is the proxy behind it.
	Core  *tunneltest.Core
	Close func()
}

// Open opens a tunnel for all traffic of the computer. What the split sends
// direct is named above.
type Open func(t *testing.T) Tunnel

// partVariable names the part that a test program plays: it plays other
// programs too, copied under their names.
const partVariable = "DXTUN_PART"

// Main is for the TestMain of a package that tests with this one. It runs the
// tests, or plays the part that this program was started for: one of ours, or
// one of parts.
func Main(m *testing.M, parts map[string]func()) {
	part, argument, _ := strings.Cut(os.Getenv(partVariable), " ")
	switch play := parts[part]; {
	case part == "app":
		playApp(argument)
	case part == "world":
		playWorld()
	case play != nil:
		play()
	default:
		os.Exit(m.Run())
	}
}

// Needed skips the test on a computer that is not made for this.
func Needed(t *testing.T) {
	t.Helper()
	if os.Getenv("DXTUN_SYSTEM") == "" {
		t.Skip("changes the network of the computer")
	}
}

// CopyAs puts a copy of this program into a folder of its own, called name.
func CopyAs(t *testing.T, name string) string {
	t.Helper()
	path, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	from, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer from.Close()
	copied := filepath.Join(t.TempDir(), name)
	to, err := os.OpenFile(copied, os.O_CREATE|os.O_WRONLY, 0o755)
	if err != nil {
		t.Fatal(err)
	}
	defer to.Close()
	if _, err := io.Copy(to, from); err != nil {
		t.Fatal(err)
	}
	return copied
}

// App has the program at path do something on the network, and gives what
// came of it (see playApp).
func App(t *testing.T, path, what string) string {
	t.Helper()
	command := exec.Command(path)
	command.Env = append(os.Environ(), partVariable+"=app "+what)
	started := time.Now()
	output, err := command.CombinedOutput()
	if err != nil {
		t.Errorf("%s: %v", what, err)
	}
	t.Logf("%s: %s (%v)", what, output, time.Since(started).Round(time.Millisecond))
	return string(output)
}
