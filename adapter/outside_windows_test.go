package adapter

import (
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/UnboundTechCo/dxtun/direct"
)

// aroundTheTunnel is what an adapter knows of the network, without one of its
// own, on a computer that is made for such tests and is on the internet.
func aroundTheTunnel(t *testing.T) *Adapter {
	t.Helper()
	if os.Getenv("DXTUN_SYSTEM") == "" {
		t.Skip("needs the internet and changes the firewall")
	}
	a := &Adapter{options: Options{Name: "dxtunTest"}}
	t.Cleanup(func() { a.Close() })
	if err := a.lookOutside(); err != nil {
		t.Fatal(err)
	}
	return a
}

// E8, F2: the servers of the real adapter are asked, over that adapter, and
// connections leave there too.
func TestOutside(t *testing.T) {
	a := aroundTheTunnel(t)
	found, err := a.LookUp(t.Context(), "github.com")
	if err != nil {
		t.Fatal(err)
	}
	outside := direct.Direct{Prepare: a.Prepare}
	site := netip.AddrPortFrom(found[0], 443)
	conn, err := outside.Connect(t.Context(), site)
	if err != nil {
		t.Fatal(err)
	}
	conn.Close()

	// Bound to another interface, it can't leave: the binding counts.
	const loopbackIndex = 1
	for family, way := range a.outside.known {
		way.index = loopbackIndex
		a.outside.known[family] = way
	}
	if conn, err := outside.Connect(t.Context(), site); err == nil {
		conn.Close()
		t.Error("connected over an interface that leads nowhere")
	}
}

// F2: the adapter hears when the network that sockets were bound to is gone.
func TestMoves(t *testing.T) {
	a := aroundTheTunnel(t)
	moves := 0
	a.OnMove(func() { moves++ })
	if _, err := a.outside.way(windows.AF_INET); err != nil {
		t.Fatal(err)
	}
	a.outside.changed()
	if moves != 0 {
		t.Error("the network is still there")
	}
	clear(a.outside.used)
	a.outside.used[wayOut{family: windows.AF_INET, id: 12345, index: 12345}] = struct{}{}
	a.outside.changed()
	a.outside.changed()
	if moves != 1 {
		t.Errorf("told %d times", moves)
	}
}

// reaches tells whether another program can connect to a DNS server.
func reaches(t *testing.T, address string) bool {
	t.Helper()
	const couldNotConnect = 7 // of curl's exit codes
	err := exec.Command("curl.exe", "--silent", "--max-time", "4", "http://"+address+"/").Run()
	failure, _ := err.(*exec.ExitError)
	return failure == nil || failure.ExitCode() != couldNotConnect
}

// asKnown tells what the filters take for this program, and as what Windows
// runs it.
func asKnown(t *testing.T) string {
	t.Helper()
	w, err := openWall("asKnown")
	if err != nil {
		t.Fatal(err)
	}
	defer w.close()
	paths, err := ownPaths()
	if err != nil {
		t.Fatal(err)
	}
	var known []string
	for _, path := range paths {
		program, err := w.program(path)
		if err != nil {
			t.Fatal(err)
		}
		known = append(known, windows.UTF16PtrToString((*uint16)(unsafe.Pointer(program.data))))
	}
	const native = 1 // PROCESS_NAME_NATIVE
	runs := make([]uint16, windows.MAX_LONG_PATH)
	size := uint32(len(runs))
	windows.QueryFullProcessImageName(windows.CurrentProcess(), native, &runs[0], &size)
	return fmt.Sprintf("%q, and runs as %q", known, windows.UTF16ToString(runs[:size]))
}

// K4: while the filters stand, only the core's program looks names up beside
// the tunnel.
func TestGuardLookups(t *testing.T) {
	a := aroundTheTunnel(t)
	const server = "8.8.8.8:53"
	if !reaches(t, server) {
		t.Skip("this network lets nobody ask " + server)
	}
	if err := a.guardLookups(); err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	if reaches(t, server) {
		t.Error("another program got through")
	}
	t.Logf("it was told after %v", time.Since(started))
	if !reaches(t, "8.8.8.8:443") {
		t.Error("it can't connect to other ports either")
	}
	conn, err := direct.Direct{Prepare: a.Prepare}.Connect(t.Context(), netip.MustParseAddrPort(server))
	if err != nil {
		t.Errorf("our own program, which is %s: %v", asKnown(t), err)
	} else {
		conn.Close()
	}
	if _, err := a.LookUp(t.Context(), "github.com"); err != nil {
		t.Errorf("a lookup of our own program: %v", err)
	}
	a.Close()
	if !reaches(t, server) {
		t.Error("the filters are still there")
	}
}

// The driver's library is the one beside the program. With another one under
// its name there is an error and no crash, however often it is tried.
func TestWrongDriver(t *testing.T) {
	system, err := windows.GetSystemDirectory()
	if err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(filepath.Join(system, "version.dll"))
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
	for _, want := range []string{"the wrong library", "make the adapter"} {
		opened, err := openSession("dxtunTest")
		if err == nil {
			opened.Close()
			t.Fatal("made an adapter with the wrong library")
		}
		if !strings.Contains(err.Error(), want) {
			t.Errorf("%v, want %q", err, want)
		}
	}
}
