//go:build linux && !android

package adapter

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/UnboundTechCo/dxtun/direct"
)

// resolvConfs are where the servers of the network stand. The second file is
// that of systemd-resolved, for when the first only names itself.
var resolvConfs = []string{"/etc/resolv.conf", "/run/systemd/resolve/resolv.conf"}

// LookUp asks the servers of the network for the IPv4 addresses of name,
// outside the tunnel (E8).
func (a *Adapter) LookUp(ctx context.Context, name string) ([]netip.Addr, error) {
	for _, path := range resolvConfs {
		text, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		if servers := a.options.others(serversIn(string(text))); len(servers) > 0 {
			return direct.Direct{Prepare: a.Prepare}.LookUp(ctx, servers, name)
		}
	}
	return nil, errNoServers
}

// takeLookups has systemd-resolved ask over the interface. Without it nothing
// is to be done: lookups go where the rules lead them.
func (a *Adapter) takeLookups() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if !resolvedRuns(ctx) {
		return nil
	}
	needed, rest := resolvedCommands(a.options.Name, a.options.DNS)
	for _, command := range needed {
		if output, err := exec.CommandContext(ctx, "resolvectl", command...).CombinedOutput(); err != nil {
			return errors.Join(err, errors.New(strings.TrimSpace(string(output))))
		}
	}
	for _, command := range rest {
		exec.CommandContext(ctx, "resolvectl", command...).Run()
	}
	return nil // it forgets all of this when the interface is gone
}

// resolvedRuns tells whether systemd-resolved does: whether something listens
// where it can be asked.
func resolvedRuns(ctx context.Context) bool {
	var dialer net.Dialer
	for network, address := range map[string]string{
		"unix": "/run/systemd/resolve/io.systemd.Resolve",
		"tcp":  "127.0.0.53:53",
	} {
		if conn, err := dialer.DialContext(ctx, network, address); err == nil {
			conn.Close()
			return true
		}
	}
	return false
}
