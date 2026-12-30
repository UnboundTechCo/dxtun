package split

import (
	"math/rand/v2"
	"net/netip"
	"testing"
)

func prefixes(texts ...string) []netip.Prefix {
	var list []netip.Prefix
	for _, text := range texts {
		list = append(list, netip.MustParsePrefix(text))
	}
	return list
}

// G2: addresses and ranges, however they overlap or touch.
func TestRanges(t *testing.T) {
	set := NewRanges(prefixes("10.0.0.0/8", "10.1.0.0/16", "11.0.0.0/8", "8.8.8.8/32", "255.255.255.0/24", "2001:db8::/32", "93.184.216.77/24"))
	if len(set) != 4 {
		t.Errorf("not joined: %v", set)
	}
	for address, want := range map[string]bool{
		"10.0.0.0": true, "11.255.255.255": true, "12.0.0.0": false, "9.255.255.255": false,
		"8.8.8.8": true, "8.8.8.7": false, "8.8.8.9": false, "0.0.0.0": false,
		"255.255.255.255": true, "255.255.254.255": false, "93.184.216.1": true, "2001:db8::1": false,
	} {
		if got := set.Contains(netip.MustParseAddr(address)); got != want {
			t.Errorf("Contains(%s) = %v", address, got)
		}
	}
	if NewRanges(nil).Contains(netip.MustParseAddr("1.1.1.1")) || !NewRanges(prefixes("0.0.0.0/0")).Contains(netip.MustParseAddr("1.1.1.1")) {
		t.Error("nothing or everything is wrong")
	}
}

func TestRangesAgreeWithTheirPrefixes(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	var list []netip.Prefix
	for range 300 {
		number := random.Uint32() & 0x0f0fffff
		address := netip.AddrFrom4([4]byte{byte(number >> 24), byte(number >> 16), byte(number >> 8), byte(number)})
		list = append(list, netip.PrefixFrom(address, 8+random.IntN(25)).Masked())
	}
	set := NewRanges(list)
	for range 20000 {
		number := random.Uint32() & 0x0f0fffff
		address := netip.AddrFrom4([4]byte{byte(number >> 24), byte(number >> 16), byte(number >> 8), byte(number)})
		want := false
		for _, prefix := range list {
			want = want || prefix.Contains(address)
		}
		if set.Contains(address) != want {
			t.Fatalf("Contains(%v) = %v", address, !want)
		}
	}
}

// G2, G3: names in all four forms.
func TestDomainSet(t *testing.T) {
	set := NewDomainSet(Domains{
		Exact:    []string{"www.exact.example"},
		Under:    []string{"Under.Example", ".dotted.example.", "ir", ""},
		Words:    []string{"Bank", ""},
		Patterns: []string{`^cdn[0-9]+\.example$`, `(`},
	})
	for name, want := range map[string]bool{
		"www.exact.example": true, "exact.example": false, "a.www.exact.example": false,
		"under.example": true, "a.b.under.example": true, "notunder.example": false, "dotted.example": true,
		"site.ir": true, "ir": true, "ir.example": false, "mybanking.example": true,
		"cdn12.example": true, "cdn.example": false, "": false,
	} {
		if got := set.Contains(name); got != want {
			t.Errorf("Contains(%q) = %v", name, got)
		}
	}
}

// G5: apps by name, by path and by folder.
func TestApps(t *testing.T) {
	folder := func(path string) bool { return path == "/opt/game" || path == `c:\games\big` }
	unix := NewApps([]string{"telegram", "/usr/bin/curl", "/opt/game/", " ", "/"}, false, folder)
	for path, want := range map[string]bool{
		"/usr/bin/telegram": true, "telegram": true, "/usr/bin/Telegram": false, "/usr/bin/telegram.exe": false,
		"/usr/bin/curl": true, "/usr/local/bin/curl": false, "/opt/game/bin/x": true, "/opt/gamepad": false, "": false,
	} {
		if got := unix.Contains(path); got != want {
			t.Errorf("Contains(%q) = %v", path, got)
		}
	}
	windows := NewApps([]string{"Telegram", "chrome.exe", `C:\Tools\Curl.exe`, "C:/Games/Big/"}, true, folder)
	for path, want := range map[string]bool{
		`C:\Users\a\Telegram.exe`: true, `C:\Users\a\telegram`: true, `C:\x\NotTelegram.exe`: false,
		`C:\Google\CHROME.EXE`: true, `c:\tools\curl.exe`: true, `c:\other\curl.exe`: false,
		`C:\Games\Big\bin\x.exe`: true, `C:\Games\Bigger\x.exe`: false, "": false,
	} {
		if got := windows.Contains(path); got != want {
			t.Errorf("Windows: Contains(%q) = %v", path, got)
		}
	}
}

// G1, G4: what each mode makes of what is known.
func TestMatch(t *testing.T) {
	addresses := []Addresses{NewRanges(prefixes("93.184.216.0/24"))}
	names := []Names{NewDomainSet(Domains{Under: []string{"listed.example"}})}
	apps := NewApps([]string{"browser"}, false, func(string) bool { return false })
	const listed, other = "93.184.216.34", "8.8.8.8"
	for _, test := range []struct {
		what    string
		split   Split
		app     string
		address string
		names   []string
		last    bool
		want    Answer
	}{
		{"off", Split{}, "", listed, nil, false, Stays},
		{"exclude, address", Split{Mode: Exclude, Addresses: addresses, Names: names}, "", listed, nil, false, Direct},
		{"exclude, app", Split{Mode: Exclude, Apps: apps}, "/bin/browser", other, nil, false, Direct},
		{"exclude, no app known", Split{Mode: Exclude, Apps: apps}, "", other, nil, false, Stays},
		{"exclude, listed name", Split{Mode: Exclude, Names: names}, "", other, []string{"a.listed.example"}, false, Direct},
		{"exclude, other name", Split{Mode: Exclude, Names: names}, "", other, []string{"b.example"}, false, Stays},
		{"exclude, no name", Split{Mode: Exclude, Names: names}, "", other, nil, false, NeedsName},
		{"exclude, no name for good", Split{Mode: Exclude, Names: names}, "", other, nil, true, Stays},
		{"exclude, names of both kinds", Split{Mode: Exclude, Names: names}, "", other, []string{"listed.example", "b.example"}, false, NeedsName},
		{"exclude, both kinds for good", Split{Mode: Exclude, Names: names}, "", other, []string{"listed.example", "b.example"}, true, Stays},
		{"exclude, addresses alone", Split{Mode: Exclude, Addresses: addresses}, "", other, nil, false, Stays},
		{"only, no rules", Split{Mode: Only}, "", other, nil, false, Stays},
		{"only, address", Split{Mode: Only, Addresses: addresses, Names: names}, "", listed, nil, false, Stays},
		{"only, other address", Split{Mode: Only, Addresses: addresses}, "", other, nil, false, Direct},
		{"only, listed name", Split{Mode: Only, Names: names}, "", other, []string{"listed.example"}, false, Stays},
		{"only, other name", Split{Mode: Only, Names: names}, "", other, []string{"b.example"}, false, Direct},
		{"only, no name", Split{Mode: Only, Names: names}, "", other, nil, false, NeedsName},
		{"only, no name for good", Split{Mode: Only, Names: names}, "", other, nil, true, Direct},
		{"only, app alone", Split{Mode: Only, Apps: apps}, "/bin/browser", other, nil, false, Stays},
		{"only, other app", Split{Mode: Only, Apps: apps}, "/bin/mail", other, nil, false, Direct},
		{"only, app and address", Split{Mode: Only, Apps: apps, Addresses: addresses}, "/bin/browser", listed, nil, false, Stays},
		{"only, app but other address", Split{Mode: Only, Apps: apps, Addresses: addresses}, "/bin/browser", other, nil, false, Direct},
	} {
		if got := test.split.Match(test.app, netip.MustParseAddr(test.address), test.names, test.last); got != test.want {
			t.Errorf("%s: got %d, want %d", test.what, got, test.want)
		}
	}
}

// E2: only an Exclude split has names asked from the device's own network.
func TestLookUpDirect(t *testing.T) {
	names := []Names{NewDomainSet(Domains{Under: []string{"listed.example"}})}
	for mode, want := range map[Mode]bool{Off: false, Exclude: true, Only: false} {
		split := Split{Mode: mode, Names: names}
		if split.LookUpDirect("listed.example") != want || split.LookUpDirect("b.example") {
			t.Errorf("mode %d", mode)
		}
	}
}
