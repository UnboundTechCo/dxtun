// Command licences lists the licence of every module that a build really
// links, on each platform, and fails on one that may not be in it: GPL, AGPL,
// LGPL, or a licence it does not know.
//
//	go run ./tools/licences -known licences.json android/arm64=. ios/arm64=.
//
// -known names what a person looked at and lets pass for now. An entry that
// covers nothing any more is wrong too, so the file stays true. -own names a
// module of ours. With -notices it also writes the notices of all modules to a
// file.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
)

func main() {
	tags := flag.String("tags", "", "build tags")
	knownFile := flag.String("known", "", "JSON file with exceptions: module or sha256 of its path, and why")
	own := flag.String("own", "", "module of ours that the build has as a dependency")
	notices := flag.String("notices", "", "file to write all notices to")
	quiet := flag.Bool("quiet", false, "print only what is wrong")
	flag.Parse()

	exceptions, err := readKnown(*knownFile)
	if err != nil {
		fail(err)
	}
	modules := map[string]*module{}
	for _, value := range flag.Args() {
		t, err := parseTarget(value)
		if err != nil {
			fail(err)
		}
		if err := collect(t, *tags, modules); err != nil {
			fail(err)
		}
	}
	withoutOwn(modules, *own)
	wrong, excepted := 0, 0
	for _, path := range sorted(modules) {
		m := modules[path]
		verdict, ok := judge(m, exceptions)
		if !ok {
			wrong++
		} else if verdict == known {
			excepted++
		}
		if !ok || !*quiet {
			fmt.Printf("%-8s %-60s %-26s %s\n", verdict, m.path, strings.Join(m.licences(), "+"), strings.Join(sorted(m.platforms), ","))
		}
	}
	if *notices != "" {
		if err := os.WriteFile(*notices, []byte(noticeText(modules)), 0o644); err != nil {
			fail(err)
		}
	}
	unused := coveringNothing(exceptions, modules)
	for _, key := range unused {
		fmt.Printf("%-8s %s: no build has it any more, take it out of the file\n", "GONE", key)
	}
	fmt.Printf("%d modules, %d not allowed, %d known exceptions still in it\n", len(modules), wrong, excepted)
	if wrong+len(unused) > 0 {
		os.Exit(1)
	}
}

// withoutOwn leaves out a module of ours, which nobody licenses to us. One with
// a licence file stays: something in it is somebody else's.
func withoutOwn(modules map[string]*module, own string) {
	if m := modules[own]; m != nil && len(m.files) == 0 {
		delete(modules, own)
	}
}

// known is the verdict on a module that only an exception lets pass.
const known = "known"

// judge says whether m may be in the build. An exception covers a module
// only while it has the licence that was looked at.
func judge(m *module, exceptions map[string]exception) (verdict string, ok bool) {
	licences := m.licences()
	if len(licences) > 0 {
		allowed := true
		for _, name := range licences {
			allowed = allowed && free[name]
		}
		if allowed {
			return "ok", true
		}
	}
	for _, key := range []string{m.path, hashed(m.path)} {
		if e, listed := exceptions[key]; listed && e.Licence == strings.Join(licences, "+") {
			return known, true
		}
	}
	if len(licences) == 0 {
		return "UNKNOWN", false
	}
	return "STOP", false
}

// exception is a module that was looked at by a person.
type exception struct {
	Licence string `json:"licence"`
	Why     string `json:"why"`
}

func readKnown(path string) (map[string]exception, error) {
	exceptions := map[string]exception{}
	if path == "" {
		return exceptions, nil
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return exceptions, json.Unmarshal(content, &exceptions)
}

// coveringNothing names the exceptions that cover none of modules, sorted.
func coveringNothing(exceptions map[string]exception, modules map[string]*module) []string {
	var nothing []string
	present := map[string]bool{}
	for path := range modules {
		present[path], present[hashed(path)] = true, true
	}
	for _, key := range sorted(exceptions) {
		if !present[key] {
			nothing = append(nothing, key)
		}
	}
	return nothing
}

func hashed(path string) string {
	sum := sha256.Sum256([]byte(path))
	return "sha256:" + hex.EncodeToString(sum[:8])
}

// noticeText is what the licences ask to pass on: every licence and notice
// file of every module, grouped by module.
func noticeText(modules map[string]*module) string {
	var text strings.Builder
	for _, path := range sorted(modules) {
		m := modules[path]
		fmt.Fprintf(&text, "%s\n%s %s\n%s\n\n", strings.Repeat("=", 72), m.path, m.version, strings.Repeat("=", 72))
		for _, name := range sorted(m.files) {
			fmt.Fprintf(&text, "%s\n\n", strings.TrimSpace(m.files[name]))
		}
	}
	return text.String()
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "licences:", err)
	os.Exit(2)
}
