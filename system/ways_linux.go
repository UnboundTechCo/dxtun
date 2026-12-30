//go:build linux && !android

package system

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// HomeWays is a test of every way that a program's traffic can take. known is
// what this tunnel is known to do otherwise.
func HomeWays(t *testing.T, open Open, known map[string]string) {
	needsHome(t)
	checkSources(t, true)
	before := State(t)
	old := map[string]func() string{
		"TCP": TalkTo(t, "tcp", "203.0.113.10:7"), "UDP": TalkTo(t, "udp", "203.0.113.10:7"),
		"IPv6": TalkTo(t, "tcp", "[2001:db8::10]:7"),
	}
	check := func(what, got, want string) {
		t.Helper()
		if other, isKnown := known[what]; isKnown {
			want = other
		}
		if got != want {
			t.Errorf("%s: %q, want %q", what, got, want)
		}
	}
	checkOld := func(when string) {
		t.Helper()
		for network, want := range map[string]string{"TCP": direct, "UDP": direct, "IPv6": directIPv6} {
			check("C1, K1: "+network+" of the core from before the tunnel, "+when, old[network](), want)
		}
	}
	checkOld("before it")
	browser, game, own := CopyAs(t, "browser"), CopyAs(t, ExcludedProgram), CopyAs(t, OwnProgram)
	const lookups = "tcp 203.0.113.10:1053"
	seen := strings.TrimSpace(App(t, browser, lookups)) // by the world, in the tests before this one
	tunnel := open(t)

	for _, way := range []struct{ what, program, do, want string }{
		{"C9: a site", browser, "tcp 203.0.113.10:443", "203.0.113.10:443"},
		{"C9, D3: QUIC", browser, "udp 203.0.113.10:443", "hello"},
		{"C6: a block page", browser, "tcp 10.10.34.34:443", "10.10.34.34:443"},
		{"C8: the router", browser, "tcp " + router + ":7", direct},
		{"C8: the router over UDP", browser, "udp " + router + ":7", direct},
		{"C8, F2: a private address farther away", browser, "tcp 10.9.9.9:7", direct},
		{"C8, F2: the same over UDP", browser, "udp 10.9.9.9:7", direct},
		{"C4: IPv6 at home", browser, "tcp [fd00:77::1]:7", directIPv6},
		{"C5: other IPv6", browser, "tcp [2001:db8::10]:443", "refused"},
		{"C3: DNS over TLS", browser, "tcp 172.18.0.2:853", "refused"},
		{"C2, K4: a lookup at the router", browser, "ask " + router + ":53 one.example", "192.0.2.1"},
		{"C2, K4: a lookup somewhere else", browser, "ask 8.8.8.8:53 two.example", "192.0.2.1"},
		{"C2, K4: a lookup of the system", browser, "name three.example", "192.0.2.1"},
		{"E2, E8: a name of the split", browser, "name " + ExcludedName, worldAddress},
		{"G4: its address", browser, "tcp " + worldAddress + ":7", direct},
		{"G5: a program of the split", game, "tcp 203.0.113.10:7", direct},
		{"C1, K1: the core", own, "tcp 203.0.113.10:7", direct},
		{"C1, K1: the core over UDP", own, "udp 203.0.113.10:7", direct},
		{"C1, K1: the core over IPv6", own, "tcp [2001:db8::10]:7", directIPv6},
		{"C1: a lookup of the core", own, "ask " + router + ":53 core.example", worldAddress},
		{"K4: what the world saw of all lookups", own, lookups, seen + " " + ExcludedName + " core.example"},
	} {
		check(way.what, App(t, way.program, way.do), way.want)
	}
	for _, simple := range []string{"1 0", "0 2147483647"} { // the groups that get a datagram socket for pings: none, all
		set(t, "ipv4/ping_group_range", simple)
		for _, address := range []string{"8.8.8.8", "10.9.9.9", router, "fd00:77::1"} {
			answered := "yes"
			if output, err := exec.Command("ping", "-c", "1", "-W", "2", address).CombinedOutput(); err != nil {
				answered = err.Error()
				t.Logf("%s", output)
			}
			check("L: a ping to "+address, answered, "yes")
		}
	}
	checkOld("with it")
	if names := tunnel.Core.Names(); len(names) > 0 {
		t.Errorf("D2: the proxy was asked for names: %v", names)
	}
	tunnel.Close()
	if after := State(t); after != before {
		t.Errorf("the tunnel left something behind:\n%s\nbefore:\n%s", after, before)
	}
	checkOld("after it")
}

// HomeSpeed is a test of how fast it is.
func HomeSpeed(t *testing.T, open Open) {
	needsHome(t)
	open(t)
	checkSpeed(t, CopyAs(t, "browser"), "203.0.113.10")
}

// HomeKilled is a test of a process that is killed: it leaves nothing behind
// that harms, and the next start tidies up. victim is the part that opens a
// tunnel without a proxy behind it, says "ready" and waits.
func HomeKilled(t *testing.T, open Open, victim string) {
	needsHome(t)
	checkSources(t, false)
	before := State(t)
	process := exec.Command(CopyAs(t, OwnProgram))
	process.Env = append(os.Environ(), partVariable+"="+victim)
	output, _ := process.StdoutPipe()
	if err := process.Start(); err != nil {
		t.Fatal(err)
	}
	said := make([]byte, 100)
	size, _ := output.Read(said)
	if got := strings.TrimSpace(string(said[:size])); got != "ready" {
		t.Errorf("it says %q", got)
	}
	browser := CopyAs(t, "browser")
	if got := App(t, browser, "tcp 203.0.113.10:443"); got != "reset" && got != "refused" {
		t.Errorf("D5: without a proxy: %q", got)
	}
	process.Process.Kill()
	process.Wait()
	for do, want := range map[string]string{
		"tcp 203.0.113.10:7": direct, "ask " + router + ":53 a.example": worldAddress, "tcp 10.9.9.9:7": direct,
	} {
		if got := App(t, browser, do); got != want {
			t.Errorf("%s: %q, want %q", do, got, want)
		}
	}
	for range 2 {
		tunnel := open(t)
		if got := App(t, browser, "tcp 203.0.113.10:443"); got != "203.0.113.10:443" {
			t.Errorf("the next tunnel: %q", got)
		}
		tunnel.Close()
	}
	if after := State(t); after != before {
		t.Errorf("something is left:\n%s\nbefore:\n%s", after, before)
	}
}

// HomeMoves is a test of the way from the cable to Wi-Fi while the tunnel is up
// (F2).
func HomeMoves(t *testing.T, open Open) {
	needsHome(t)
	checkSources(t, true)
	open(t)
	browser := CopyAs(t, "browser")
	call := TalkTo(t, "udp", "203.0.113.10:7")
	if got := call(); got != direct {
		t.Errorf("before: %q", got)
	}
	runIP(t, toWifi)
	if got := call(); got != directWifi {
		t.Errorf("a UDP socket of the core: %q", got)
	}
	for do, want := range map[string]string{
		"tcp 10.9.9.9:7": directWifi, "udp 10.9.9.9:7": directWifi, "tcp 203.0.113.10:443": "203.0.113.10:443",
		"tcp 192.168.78.1:7": directWifi,
	} {
		if got := App(t, browser, do); got != want {
			t.Errorf("%s: %q, want %q", do, got, want)
		}
	}
}
