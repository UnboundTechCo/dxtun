package names

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"slices"
)

const (
	// localTTL is how many seconds an answer of the device's own resolver
	// counts, which doesn't say how long it may (E8).
	localTTL = 60
	// localTime is how long that resolver may take. When it stays silent, the
	// rest is for the other way.
	localTime = lookupTime / 2
)

// askLocal asks the network the device is on (E2, E8).
func (n *Names) askLocal(ctx context.Context, q query) (*answer, error) {
	ctx, cancel := context.WithTimeout(ctx, lookupTime)
	defer cancel()
	if q.kind == kindA && q.class == classIN {
		addresses, err := n.local(ctx, q.name)
		var none *net.DNSError
		if err == nil || errors.As(err, &none) && none.IsNotFound {
			addresses = slices.DeleteFunc(addresses, func(address netip.Addr) bool { return !address.Unmap().Is4() })
			a, ok := parseAnswer(q.reply(codeSuccess, addresses[:min(len(addresses), 255)], localTTL), q)
			if !ok {
				return nil, errGaveUp
			}
			return a, nil
		}
	}
	message, err := n.options.Plain(ctx, q.message)
	if err != nil {
		return nil, err
	}
	a, ok := parseAnswer(message, q)
	if !ok {
		return nil, errors.New("no answer to what was asked")
	}
	return a, nil
}

func (n *Names) local(ctx context.Context, name string) ([]netip.Addr, error) {
	ctx, cancel := context.WithTimeout(ctx, localTime)
	defer cancel()
	return n.options.Local(ctx, name)
}
