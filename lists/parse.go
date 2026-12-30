package lists

import (
	"fmt"
	"net/netip"
	"strconv"
	"strings"

	"github.com/UnboundTechCo/dxtun/split"
)

// parse reads the lines between the first and the signature. A kind of line
// it does not know is for newer readers and left out. A line it knows and
// cannot read makes the whole list wrong.
func parse(lines string) (List, error) {
	var list List
	names := map[string]*[]string{
		"name":    &list.Names.Exact,
		"under":   &list.Names.Under,
		"word":    &list.Names.Words,
		"pattern": &list.Names.Patterns,
	}
	number := 1
	for line := range strings.Lines(lines) {
		number++
		kind, rest, _ := strings.Cut(strings.TrimSuffix(line, "\n"), " ")
		if kind == "ip" {
			addresses, valid := parseRange(rest)
			if !valid {
				return List{}, fmt.Errorf("line %d has no addresses", number)
			}
			list.Addresses = append(list.Addresses, addresses)
		} else if of, known := names[kind]; known {
			if rest == "" {
				return List{}, fmt.Errorf("line %d has no name", number)
			}
			*of = append(*of, rest)
		}
	}
	list.Addresses = list.Addresses.Joined()
	return list, nil
}

// parseRange reads "2.57.3.0 256": the first address and how many there are.
func parseRange(text string) (split.Range, bool) {
	start, size, _ := strings.Cut(text, " ")
	first, err := netip.ParseAddr(start)
	if err != nil {
		return split.Range{}, false
	}
	count, err := strconv.ParseUint(size, 10, 64)
	if err != nil {
		return split.Range{}, false
	}
	return split.NewRange(first, count)
}
