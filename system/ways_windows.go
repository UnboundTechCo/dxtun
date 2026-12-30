package system

import (
	"strings"
	"testing"
)

// Ways is a test of every way that a program's traffic can take. It takes the
// whole traffic of the computer for a moment. What a program is answered tells
// the way: the proxy of the test answers at every address, also at those that
// nobody has in the real world.
func Ways(t *testing.T, open Open) {
	Needed(t)
	const nobody, real = "203.0.113.10", "1.1.1.1"
	tunnel := open(t)
	browser, game, own := CopyAs(t, "browser.exe"), CopyAs(t, ExcludedProgram+".exe"), CopyAs(t, OwnProgram+".exe")
	for _, way := range []struct{ what, program, do, want string }{
		{"C9: a site", browser, "tcp " + nobody + ":443", nobody + ":443"},
		{"C9, D3: QUIC", browser, "udp " + nobody + ":443", "hello"},
		{"C6: a block page", browser, "tcp 10.10.34.34:443", "10.10.34.34:443"},
		{"C5: IPv6", browser, "tcp [2001:db8::10]:443", "refused"},
		{"C2: a lookup", browser, "ask " + real + ":53 one.example", "192.0.2.1"},
		{"K4: a lookup of the system", browser, "name two.example", "192.0.2.1"},
	} {
		if got := App(t, way.program, way.do); got != way.want {
			t.Errorf("%s: %q, want %q", way.what, got, way.want)
		}
	}
	through := len(tunnel.Core.Streams())
	for _, program := range []string{game, own} { // G5, K1
		if got := App(t, program, "tcp "+real+":80"); !strings.HasPrefix(got, "HTTP/1.1 400") {
			t.Errorf("%s got %q", program, got)
		}
	}
	if got := App(t, own, "ask "+real+":53 one.one.one.one"); got != "1.1.1.1" && got != "1.0.0.1" {
		t.Errorf("a lookup of the core: %q", got)
	}
	if now := len(tunnel.Core.Streams()); now != through {
		t.Errorf("%d of them went through the proxy", now-through)
	}
	checkSpeed(t, browser, nobody)
	tunnel.Close()
	if got := App(t, browser, "tcp "+real+":80"); !strings.HasPrefix(got, "HTTP/1.1 400") {
		t.Errorf("after the tunnel: %q", got)
	}
	// The next one works at once (H4).
	open(t)
	if got := App(t, browser, "tcp "+nobody+":443"); got != nobody+":443" {
		t.Errorf("in the next tunnel: %q", got)
	}
}
