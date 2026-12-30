package names

import (
	"context"
	"encoding/binary"
	"net/netip"
	"slices"
	"strings"
	"time"
)

// mostNames is how many names are remembered for one address. Large networks
// serve thousands of sites from the same.
const mostNames = 8

// remember keeps the answer to q, and whose the addresses in it are.
func (n *Names) remember(q query, a *answer) {
	if a.keep > 0 {
		n.answers.change(q.question, func(kept) kept { return kept{answer: a, since: time.Now()} })
	}
	if q.name == "" {
		return
	}
	for _, address := range a.addresses {
		n.known.change(address, func(before []string) []string {
			if slices.Contains(before, q.name) {
				return before
			}
			return append(slices.Clone(before[max(0, len(before)-mostNames+1):]), q.name)
		})
	}
}

// Of gives the names that were answered with address (E5).
func (n *Names) Of(address netip.Addr) []string {
	names, _ := n.known.get(address)
	return names
}

// Reset ends the connections to the resolver and forgets the answers: they
// may be another network's. Whose an address is stays known, as the apps
// still use it.
func (n *Names) Reset() {
	n.answers.forget()
	n.resolver.reset()
}

// Close gives up every lookup under way.
func (n *Names) Close() {
	n.stop()
	n.resolver.close()
}

// Lookup asks for name the way an app's lookup is asked, but always anew
// (E9).
func (n *Names) Lookup(ctx context.Context, name string) error {
	message := []byte{0, 0, flagRecursion >> 8, 0, 0, 1, 0, 0, 0, 0, 0, 0}
	name = strings.ToLower(strings.Trim(name, "."))
	for label := range strings.SplitSeq(name, ".") {
		message = append(append(message, byte(len(label))), label...)
	}
	message = binary.BigEndian.AppendUint16(append(message, 0), kindA)
	q, ok := parseQuery(binary.BigEndian.AppendUint16(message, classIN))
	if !ok || q.name != name {
		return errNotAName
	}
	_, err := n.ask(ctx, q)
	return err
}
