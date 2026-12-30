package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

const (
	mitText  = "Permission is hereby granted, free of charge, to any person\nobtaining a copy of this software ... without restriction, including"
	bsd3Text = "// Redistribution and use in source and binary forms, with or\n// without modification ... be used to endorse or promote products derived"
	gpl3Text = "                    GNU GENERAL PUBLIC LICENSE\n                       Version 3, 29 June 2007\n"
	lgplText = "GNU LESSER GENERAL PUBLIC LICENSE\n   Version 3, 29 June 2007"
	mplText  = "Mozilla Public License Version 2.0 ... Covered Software"
	mplNote  = "\"Secondary License\" means either the GNU General Public License, Version 2.0, the GNU Lesser General Public License, Version 2.1, the GNU Affero General Public License, Version 3.0"
)

func TestClassify(t *testing.T) {
	for text, want := range map[string][]string{
		mitText:           {"MIT"},
		bsd3Text:          {"BSD-3-Clause"},
		gpl3Text:          {"GPL"},
		lgplText:          {"LGPL"},
		mplText:           {"MPL-2.0"},
		mplText + mplNote: {"MPL-2.0"},
		"all mine":        nil,
	} {
		if got := classify(text); !slices.Equal(got, want) {
			t.Errorf("classify(%.40q) = %v, want %v", text, got, want)
		}
	}
}

func testModule(path, text string) *module {
	return &module{path: path, files: map[string]string{"LICENSE": text}, platforms: map[string]bool{"android": true}}
}

func TestJudge(t *testing.T) {
	exceptions := map[string]exception{
		"example.com/looked-at":      {Licence: "LGPL"},
		hashed("example.com/hidden"): {Licence: "GPL"},
	}
	for _, test := range []struct {
		m    *module
		want string
		ok   bool
	}{
		{testModule("example.com/a", mitText), "ok", true},
		{testModule("example.com/b", gpl3Text), "STOP", false},
		{testModule("example.com/c", mitText+gpl3Text), "STOP", false},
		{testModule("example.com/d", "all mine"), "UNKNOWN", false},
		{testModule("example.com/looked-at", lgplText), "known", true},
		{testModule("example.com/hidden", gpl3Text), "known", true},
		// An exception does not outlive a change of licence.
		{testModule("example.com/looked-at", gpl3Text), "STOP", false},
	} {
		if verdict, ok := judge(test.m, exceptions); verdict != test.want || ok != test.ok {
			t.Errorf("judge(%s) = %s %v, want %s %v", test.m.path, verdict, ok, test.want, test.ok)
		}
	}
}

// An exception whose module left the build has to leave the file too.
func TestAnExceptionForNothingIsNamed(t *testing.T) {
	exceptions := map[string]exception{
		"example.com/looked-at":      {Licence: "LGPL"},
		hashed("example.com/hidden"): {Licence: "GPL"},
		"example.com/gone":           {Licence: "GPL"},
	}
	modules := map[string]*module{
		"example.com/looked-at": testModule("example.com/looked-at", lgplText),
		"example.com/hidden":    testModule("example.com/hidden", gpl3Text),
	}
	if got := coveringNothing(exceptions, modules); !slices.Equal(got, []string{"example.com/gone"}) {
		t.Errorf("covering nothing: %v", got)
	}
}

// A folder's own licence counts beside the module's.
func TestAddFilesWalksUp(t *testing.T) {
	root := t.TempDir()
	inner := filepath.Join(root, "a", "b")
	if err := os.MkdirAll(inner, 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(root, "LICENSE"), []byte(mitText), 0o644)
	os.WriteFile(filepath.Join(inner, "COPYING"), []byte(gpl3Text), 0o644)
	os.WriteFile(filepath.Join(inner, "licence.go"), []byte("package b"), 0o644)
	m := &module{files: map[string]string{}}
	if err := m.addFiles(root, inner); err != nil {
		t.Fatal(err)
	}
	if got := m.licences(); !slices.Equal(got, []string{"GPL", "MIT"}) {
		t.Errorf("licences = %v", got)
	}
}

// Our own module needs no licence, but what it carries of others does.
func TestOurOwnModuleIsLeftOut(t *testing.T) {
	modules := map[string]*module{"example.com/ours": {}, "example.com/theirs": {}}
	withoutOwn(modules, "example.com/ours")
	if len(modules) != 1 || modules["example.com/theirs"] == nil {
		t.Errorf("left: %v", sorted(modules))
	}
	modules["example.com/ours"] = &module{files: map[string]string{"x/LICENSE": "somebody else's"}}
	withoutOwn(modules, "example.com/ours")
	if len(modules) != 2 {
		t.Error("left out with a licence file in it")
	}
}
