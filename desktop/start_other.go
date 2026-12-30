//go:build !windows && (!linux || android)

package desktop

import (
	"errors"

	"github.com/UnboundTechCo/dxtun"
	"github.com/UnboundTechCo/dxtun/adapter"
)

// Start is not there on this system: here the app opens the interface.
func Start(adapter.Options, dxtun.Config) (*dxtun.Tunnel, error) { return nil, errors.ErrUnsupported }
