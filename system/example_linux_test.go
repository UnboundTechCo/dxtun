//go:build linux && !android

package system

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"testing"

	"github.com/UnboundTechCo/dxtun/tunneltest"
)

// The program of examples/desktop, started like somebody does who tries dxtun for
// the first time: it takes the traffic, leaves out what it was told to, and puts
// everything back in the end.
func TestHomeExample(t *testing.T) {
	needsHome(t)
	path := os.Getenv("DXTUN_EXAMPLE")
	if path == "" {
		t.Skip("DXTUN_EXAMPLE names no program")
	}
	before := State(t)
	core := tunneltest.NewCore(t)
	example := exec.Command(path, "-proxy", fmt.Sprintf("127.0.0.1:%d", core.Port()), "-own", OwnProgram, "-around", ExcludedName)
	example.Stderr = os.Stderr
	output, err := example.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := example.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { example.Process.Kill() }) // it has ended by then, unless this failed
	if ready, err := bufio.NewReader(output).ReadString('\n'); err != nil {
		t.Fatalf("it is not up: %q, %v", ready, err)
	}

	browser := CopyAs(t, "browser")
	for _, way := range []struct{ what, do, want string }{
		{"a site", "tcp 203.0.113.10:443", "203.0.113.10:443"},
		{"a lookup", "name one.example", "192.0.2.1"},
		{"IPv6", "tcp [2001:db8::10]:443", "refused"},
		{"a site that goes around it", "name " + ExcludedName, worldAddress},
		{"its address", "tcp " + worldAddress + ":7", direct},
	} {
		if got := App(t, browser, way.do); got != way.want {
			t.Errorf("%s: %q, want %q", way.what, got, way.want)
		}
	}

	if err := example.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	if err := example.Wait(); err != nil {
		t.Errorf("it ended with %v", err)
	}
	if after := State(t); after != before {
		t.Errorf("it left something behind:\n%s\nbefore:\n%s", after, before)
	}
}
