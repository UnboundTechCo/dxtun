//go:build unix

package dxtun

import (
	"errors"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/UnboundTechCo/dxtun/direct"
)

// C4, C8, F1: the network the device is on is reached outside the tunnel, on
// a socket that was prepared for that.
func TestDirect(t *testing.T) {
	prepared := make(chan string, 10)
	w := newWorld(t, func(c *Config) {
		c.Prepare = func(network string, _ uintptr) error { prepared <- network; return nil }
	})
	address := home(t)
	echo(t, w.dial(t, address), "hello")
	if network := <-prepared; network != "tcp4" {
		t.Errorf("prepared for %s", network)
	}
	echo(t, w.talk(t, address), "hello")
	if network := <-prepared; network != "udp4" {
		t.Errorf("prepared for %s", network)
	}
	w.watched.did(func() {
		if len(w.core.Streams()) > 0 || w.watched.connections > 0 || len(w.watched.ports) > 0 {
			t.Error("the proxy saw it, or it was counted")
		}
	})
}

// F1: a socket that the system keeps in the tunnel is not used. The log says so,
// unless there is simply no network.
func TestNotPrepared(t *testing.T) {
	var network atomic.Bool
	w := newWorld(t, func(c *Config) {
		c.Prepare = func(string, uintptr) error {
			if network.Load() {
				return errors.New("not at home")
			}
			return direct.ErrNoNetwork
		}
	})
	w.refused(t, home(t))
	if log := w.watched.log(); log != "" {
		t.Errorf("without a network the log says %q", log)
	}
	network.Store(true)
	w.refused(t, home(t))
	if len(w.core.Streams()) > 0 {
		t.Error("it went another way")
	}
	if log := w.watched.log(); !strings.Contains(log, "did not let the socket out") || strings.Contains(log, "home") {
		t.Errorf("the log says %q", log)
	}
}
