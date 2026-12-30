//go:build linux && !android

package system

import (
	"os"
	"testing"
)

const homeVariable = "DXTUN_HOME"

// InHome makes a home and the world behind it, and runs the tests of this
// program whose names fit pattern there. These are made of the functions below,
// which skip a test that something else started.
func InHome(t *testing.T, pattern string) {
	Needed(t)
	buildNetwork(t)
	home := inSpace(homeSpace, CopyAs(t, OwnProgram), "-test.v", "-test.run="+pattern)
	home.Env = append(os.Environ(), homeVariable+"=1")
	output, err := home.CombinedOutput()
	t.Logf("%s", output)
	if err != nil {
		t.Error(err)
	}
}

func needsHome(t *testing.T) {
	t.Helper()
	if os.Getenv(homeVariable) == "" {
		t.Skip("InHome starts it")
	}
}

// checkSources has the computer check the source of what arrives strictly, as
// some distributions do, or loosely.
func checkSources(t *testing.T, strictly bool) {
	t.Helper()
	value := "2"
	if strictly {
		value = "1"
	}
	for _, one := range []string{"all", "default", "cable", "wifi"} { // the highest counts
		set(t, "ipv4/conf/"+one+"/rp_filter", value)
	}
}

const (
	router     = "192.168.77.1"
	direct     = "192.168.77.2 said hello" // what the world says to who comes over the cable
	directIPv6 = "fd00:77::2 said hello"
	directWifi = "192.168.78.2 said hello"
)
