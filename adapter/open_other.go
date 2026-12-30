//go:build !windows && (!linux || android)

package adapter

import (
	"context"
	"errors"
	"net/netip"

	"github.com/UnboundTechCo/dxtun/device"
)

// Adapter is the interface, as long as it is open.
type Adapter struct{ device.Device }

// Up is for the systems on which this package opens the interface.
func Up(name string) (up, ours bool) { return false, false }

// Open is not there on this system: here the app opens the interface.
func Open(Options) (*Adapter, error) { return nil, errors.ErrUnsupported }

// Prepare takes a socket out of the tunnel.
func (*Adapter) Prepare(string, uintptr) error { return errors.ErrUnsupported }

// OnMove never calls moved.
func (*Adapter) OnMove(moved func()) {}

// LookUp asks the servers of the network.
func (*Adapter) LookUp(context.Context, string) ([]netip.Addr, error) {
	return nil, errors.ErrUnsupported
}
