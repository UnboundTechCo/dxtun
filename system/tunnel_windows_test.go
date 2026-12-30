package system

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/UnboundTechCo/dxtun/adapter"
)

// driverVariable names the wintun.dll to test with.
const driverVariable = "DXTUN_WINTUN"

// installDriver puts the driver's library beside this program, as the app's
// installer does.
func installDriver(t *testing.T, path string) {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(program), "wintun.dll"), content, 0o600); err != nil {
		t.Fatal(err)
	}
}

// B6, C, F2, G5, H4, K1, K4.
func TestWindows(t *testing.T) {
	path := os.Getenv(driverVariable)
	if path == "" {
		t.Skip(driverVariable + " names no driver")
	}
	installDriver(t, path)
	Ways(t, open)
}

// Without the driver the tunnel says so and leaves nothing behind.
func TestWindowsWithoutTheDriver(t *testing.T) {
	Needed(t)
	if os.Getenv(driverVariable) != "" {
		t.Skip("it is there")
	}
	tunnel, err := openTunnel(9, func(string) {})
	if err == nil {
		tunnel.Close()
		t.Fatal("started")
	}
	t.Log(err)
	if up, _ := adapter.Up(interfaceName); up {
		t.Error("the interface is there")
	}
}
