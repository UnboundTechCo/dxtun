//go:build linux && !android

package adapter

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const (
	sourceChecks = "/proc/sys/net/ipv4/conf/"
	sourceCheck  = "/rp_filter"

	strictCheck = "1"
	looseCheck  = "2"
)

// letAnswersIn has the system take answers to our own sockets. A strict check
// (RFC 3704, 2.2) drops what arrives at another interface than the one that its
// sender would be reached over, and that is ours now, for everyone.
func (a *Adapter) letAnswersIn() error {
	a.markAnswers()
	return a.loosenSourceCheck()
}

// markAnswers is for a check that a firewall does (see marks). It may fail:
// without nft there hardly is such a firewall, and the tunnel works without the
// marks everywhere else.
func (a *Adapter) markAnswers() {
	nft := func(input string, arguments ...string) error {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		command := exec.CommandContext(ctx, "nft", arguments...)
		command.Stdin = strings.NewReader(input)
		return command.Run()
	}
	if nft(marks(a.options.Name, a.options.Keep), "-f", "-") == nil {
		a.later(func() { nft("", "delete", "table", "inet", a.options.Name) })
	}
}

// loosenSourceCheck is for the check that the system does. The loose one still
// drops senders that can't be reached at all.
func (a *Adapter) loosenSourceCheck() error {
	const all = sourceChecks + "all" + sourceCheck
	before, err := os.ReadFile(all)
	if err != nil {
		return err
	}
	strict, err := checksStrictly(string(bytes.TrimSpace(before)))
	if err != nil || !strict {
		return err
	}
	if err := os.WriteFile(all, []byte(looseCheck), 0o644); err != nil {
		return err
	}
	a.later(func() { os.WriteFile(all, before, 0o644) })
	return nil
}

// checksStrictly tells whether any interface does. The higher of its own
// value and the one for all counts.
func checksStrictly(all string) (bool, error) {
	if all == looseCheck || all == strictCheck {
		return all == strictCheck, nil
	}
	files, err := filepath.Glob(sourceChecks + "*" + sourceCheck)
	if err != nil {
		return false, err
	}
	for _, file := range files {
		if value, err := os.ReadFile(file); err == nil && string(bytes.TrimSpace(value)) == strictCheck {
			return true, nil
		}
	}
	return false, nil
}
