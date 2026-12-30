// Package peek reads which site a connection is for from the first bytes the
// app sends (G4).
package peek

import (
	"bytes"
	"net"
	"net/netip"
	"strings"
)

// State is what is known about the name.
type State int

const (
	// NotYet: more bytes may tell.
	NotYet State = iota
	// None: these bytes tell no name, and more won't either.
	None
	// Found: the name is there.
	Found
)

// Most is how many bytes a name is looked for in.
const Most = 16 << 10

// Stream reads the name from the first bytes of a TCP connection: TLS or HTTP.
// The name is in small letters.
func Stream(first []byte) (name string, state State) {
	if len(first) == 0 {
		return "", NotYet
	}
	if first[0] == recordHandshake {
		name, state = fromTLS(first)
	} else {
		name, state = fromHTTP(first)
	}
	if state == NotYet && len(first) >= Most {
		return "", None
	}
	return name, state
}

// host is a name an app gave, in the form that rules compare, if it is one.
func host(text string) (string, State) {
	if name, _, err := net.SplitHostPort(text); err == nil {
		text = name
	}
	text = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(text), "."))
	if _, err := netip.ParseAddr(strings.Trim(text, "[]")); err == nil || text == "" || len(text) > 253 {
		return "", None
	}
	for _, letter := range text {
		if letter <= ' ' || letter > '~' || strings.ContainsRune(`/\:@[]`, letter) {
			return "", None
		}
	}
	return text, Found
}

const (
	longestMethod = 10
	hostField     = "host:"
)

// fromHTTP reads the Host field of a request (RFC 9112).
func fromHTTP(first []byte) (string, State) {
	method, _, whole := bytes.Cut(first[:min(len(first), longestMethod+1)], []byte(" "))
	for _, letter := range method {
		if letter < 'A' || letter > 'Z' {
			return "", None
		}
	}
	if !whole {
		if len(method) > longestMethod {
			return "", None
		}
		return "", NotYet
	}
	rest := first
	for number := 0; ; number++ {
		line, after, whole := bytes.Cut(rest, []byte("\n"))
		if !whole {
			return "", NotYet
		}
		line = bytes.TrimSuffix(line, []byte("\r"))
		switch {
		case number == 0 && !bytes.Contains(line, []byte(" HTTP/")), number > 0 && len(line) == 0:
			return "", None
		case number > 0 && len(line) > len(hostField) && strings.EqualFold(string(line[:len(hostField)]), hostField):
			return host(string(line[len(hostField):]))
		}
		rest = after
	}
}
