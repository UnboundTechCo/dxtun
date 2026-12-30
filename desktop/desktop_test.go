package desktop

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/UnboundTechCo/dxtun"
	"github.com/UnboundTechCo/dxtun/adapter"
)

// G5: the folders of this computer are told from its programs.
func TestPrograms(t *testing.T) {
	folder := t.TempDir()
	if err := os.Mkdir(filepath.Join(folder, "steam"), 0o755); err != nil {
		t.Fatal(err)
	}
	apps := Programs([]string{"firefox", filepath.Join(folder, "steam"), filepath.Join(folder, "one", "game")})
	elsewhere := filepath.Join(folder, "elsewhere")
	for path, want := range map[string]bool{
		filepath.Join(elsewhere, "firefox"):               true,
		filepath.Join(elsewhere, "FireFox"):               runtime.GOOS == "windows", // which doesn't mind the case
		filepath.Join(elsewhere, "chrome"):                false,
		filepath.Join(folder, "steam", "deep", "program"): true,
		filepath.Join(folder, "one", "game"):              true,
		filepath.Join(elsewhere, "game"):                  false,
	} {
		if got := apps.Contains(path); got != want {
			t.Errorf("%s: %v, want %v", path, got, want)
		}
	}
}

// K1: without the names of the core's programs nothing is opened. How a tunnel
// starts otherwise is tested in package system.
func TestStartNeedsTheNamesOfTheCore(t *testing.T) {
	if _, err := Start(adapter.Options{Name: "dxtunTest"}, dxtun.Config{}); err == nil {
		t.Error("started")
	}
	if up, _ := adapter.Up("dxtunTest"); up {
		t.Error("the interface is there")
	}
}
