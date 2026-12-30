package main

import (
	"regexp"
	"strings"
)

// mark is a phrase that tells a licence from its text.
type mark struct {
	name    string
	phrases []string
	without []string
}

// marks are looked for in a licence text with its white space made single
// spaces and in lower case.
var marks = []mark{
	{name: "AGPL", phrases: []string{"gnu affero general public license version"}},
	{name: "LGPL", phrases: []string{"gnu lesser general public license version"}},
	{name: "LGPL", phrases: []string{"gnu library general public license version"}},
	{name: "GPL", phrases: []string{"gnu general public license version 3, 29 june 2007"}},
	{name: "GPL", phrases: []string{"gnu general public license version 2, june 1991"}},
	{name: "GPL", phrases: []string{"terms of the gnu general public license as published by"}},
	{name: "MPL-2.0", phrases: []string{"mozilla public license", "2.0", "covered software"}},
	{name: "EPL", phrases: []string{"eclipse public license"}},
	{name: "Apache-2.0", phrases: []string{"apache license", "version 2.0"}},
	{name: "MIT", phrases: []string{"permission is hereby granted, free of charge, to any person obtaining a copy", "without restriction"}},
	{name: "ISC", phrases: []string{"permission to use, copy, modify, and", "distribute this software for any purpose with or without fee is hereby granted"}},
	{name: "BSD-3-Clause", phrases: []string{"redistribution and use in source and binary forms", "endorse or promote products"}},
	{name: "BSD-2-Clause", phrases: []string{"redistribution and use in source and binary forms"}, without: []string{"endorse or promote products"}},
	{name: "BSD-3-Clause", phrases: []string{"bsd 3-clause", "redistribution and use"}},
	{name: "Unlicense", phrases: []string{"this is free and unencumbered software released into the public domain"}},
	{name: "CC0-1.0", phrases: []string{"cc0 1.0 universal"}},
	{name: "Zlib", phrases: []string{"altered source versions must be plainly marked as such"}},
	{name: "BSL-1.0", phrases: []string{"boost software license - version 1.0"}},
}

// free are the licences that every program may carry as they are.
var free = map[string]bool{
	"MIT": true, "ISC": true, "BSD-2-Clause": true, "BSD-3-Clause": true,
	"Apache-2.0": true, "MPL-2.0": true, "Unlicense": true, "CC0-1.0": true,
	"Zlib": true, "BSL-1.0": true,
}

var spaces = regexp.MustCompile(`[\s*#/;]+`)

// classify names the licences whose text is in content, each once.
func classify(content string) []string {
	text := strings.ToLower(spaces.ReplaceAllString(content, " "))
	var found []string
	seen := map[string]bool{}
	for _, m := range marks {
		if !seen[m.name] && m.in(text) {
			seen[m.name] = true
			found = append(found, m.name)
		}
	}
	return found
}

func (m mark) in(text string) bool {
	for _, phrase := range m.phrases {
		if !strings.Contains(text, phrase) {
			return false
		}
	}
	for _, phrase := range m.without {
		if strings.Contains(text, phrase) {
			return false
		}
	}
	return true
}
