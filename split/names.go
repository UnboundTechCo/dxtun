package split

import (
	"regexp"
	"strings"
)

// Domains is a list of names in the four forms such lists have.
type Domains struct {
	// Exact are names that fit alone, Under those that fit with all below
	// them, Words what a name has in it, Patterns regular expressions.
	Exact, Under, Words, Patterns []string
}

// DomainSet is a set of names made from Domains.
type DomainSet struct {
	exact, under map[string]struct{}
	words        []string
	patterns     []*regexp.Regexp
}

// NewDomainSet makes the set of all names that fit domains. A pattern that is
// not one is left out.
func NewDomainSet(domains Domains) *DomainSet {
	set := &DomainSet{exact: setOf(domains.Exact), under: setOf(domains.Under)}
	for _, word := range domains.Words {
		if word != "" {
			set.words = append(set.words, strings.ToLower(word))
		}
	}
	for _, pattern := range domains.Patterns {
		if compiled, err := regexp.Compile(pattern); err == nil {
			set.patterns = append(set.patterns, compiled)
		}
	}
	return set
}

func setOf(names []string) map[string]struct{} {
	set := make(map[string]struct{}, len(names))
	for _, name := range names {
		if name = Plain(name); name != "" {
			set[name] = struct{}{}
		}
	}
	return set
}

// Plain is name the way sets are asked for it.
func Plain(name string) string {
	return strings.ToLower(strings.Trim(name, "."))
}

// Contains tells whether name fits.
func (d *DomainSet) Contains(name string) bool {
	if _, found := d.exact[name]; found {
		return true
	}
	if len(d.under) > 0 {
		for rest, more := name, true; more; _, rest, more = strings.Cut(rest, ".") {
			if _, found := d.under[rest]; found {
				return true
			}
		}
	}
	for _, word := range d.words {
		if strings.Contains(name, word) {
			return true
		}
	}
	for _, pattern := range d.patterns {
		if pattern.MatchString(name) {
			return true
		}
	}
	return false
}
