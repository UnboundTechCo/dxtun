//go:build windows || (linux && !android)

package desktop

import (
	"errors"
	"fmt"

	"github.com/UnboundTechCo/dxtun"
	"github.com/UnboundTechCo/dxtun/adapter"
	"github.com/UnboundTechCo/dxtun/owner"
)

var errNoPrograms = errors.New("the core's own programs are not named")

// Start opens the interface that options describe, leads the traffic of the
// computer into it and starts the tunnel that config describes. Of options it
// fills in Keep, and of config what follows from the interface: Device, MTU,
// DNS, Prepare, LookUp and Owner.
//
// config.Own are the core's programs. They stay outside, with the connections
// that they have already (K1).
func Start(options adapter.Options, config dxtun.Config) (*dxtun.Tunnel, error) {
	if config.Own == nil {
		return nil, errNoPrograms // their connections would go in circles
	}
	options.Keep = owner.Connections(config.Own.Contains)
	opened, err := adapter.Open(options)
	if err != nil {
		return nil, fmt.Errorf("the VPN interface: %w", err)
	}
	ready := false
	defer func() {
		if !ready {
			opened.Close() // also after a bug: it leads all traffic of the computer (A3)
		}
	}()
	config.Device, config.MTU, config.DNS = opened, options.MTU, options.DNS
	config.Prepare, config.LookUp, config.Owner = opened.Prepare, opened.LookUp, owner.New().Find
	tunnel, err := dxtun.Start(config)
	if err != nil {
		return nil, err
	}
	opened.OnMove(tunnel.Moved)
	ready = true
	return tunnel, nil
}
