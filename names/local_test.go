package names

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"testing"
	"testing/synctest"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

// E2, E8: excluded names are asked from the device's own network, which the
// resolver behind the proxy never hears of.
func TestDirectNames(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &server{}
		var plain []string
		local := func(_ context.Context, name string) ([]netip.Addr, error) {
			switch name {
			case "found.direct":
				return []netip.Addr{netip.MustParseAddr("::ffff:192.168.1.7"), netip.MustParseAddr("fd00::1")}, nil
			case "missing.direct":
				return nil, &net.DNSError{IsNotFound: true}
			}
			return nil, errors.New("the resolver is broken")
		}
		names, stop := begin(t, s, func(o *Options) {
			o.Local = local
			o.Plain = func(_ context.Context, message []byte) ([]byte, error) {
				q, _ := parseQuery(message)
				plain = append(plain, q.name)
				return q.reply(codeSuccess, []netip.Addr{anAddress}, 5), nil
			}
		})
		defer stop()
		found := look(t, names, "found.direct.", dnsmessage.TypeA)
		if len(found.Answers) != 1 || found.Answers[0].Body.(*dnsmessage.AResource).A != [4]byte{192, 168, 1, 7} || found.Answers[0].Header.TTL != localTTL {
			t.Errorf("found: %+v", found)
		}
		equal(t, "known", names.Of(netip.MustParseAddr("192.168.1.7")), []string{"found.direct"})
		if missing := look(t, names, "missing.direct.", dnsmessage.TypeA); missing.RCode != dnsmessage.RCodeSuccess || len(missing.Answers) != 0 {
			t.Errorf("missing: %+v", missing)
		}
		if broken := look(t, names, "broken.direct.", dnsmessage.TypeA); len(broken.Answers) != 1 {
			t.Errorf("broken: %+v", broken)
		}
		look(t, names, "found.direct.", dnsmessage.TypeTXT)
		equal(t, "asked plainly", plain, []string{"broken.direct", "found.direct"})
		if s.dialed > 0 || len(s.counted) > 0 {
			t.Error("the resolver behind the proxy heard of it")
		}
	})
}

// I3: a lookup that failed outside the tunnel is told of as well, but it is not
// one of the proxy's (I2).
func TestAFailureOutsideTheTunnelIsTold(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &server{}
		names, stop := begin(t, s, nil)
		defer stop()
		if answer := look(t, names, "a.direct.", dnsmessage.TypeA); answer.RCode != dnsmessage.RCodeServerFailure {
			t.Errorf("%v", answer.RCode)
		}
		if s.failed != 1 || len(s.counted) > 0 {
			t.Errorf("told of %d failures, %d lookups counted", s.failed, len(s.counted))
		}
	})
}

// E8: a local resolver that stays silent leaves time for the other way.
func TestASilentLocalResolver(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		names, stop := begin(t, &server{}, func(o *Options) {
			o.Local = func(ctx context.Context, _ string) ([]netip.Addr, error) {
				<-ctx.Done()
				return nil, ctx.Err()
			}
			o.Plain = func(ctx context.Context, message []byte) ([]byte, error) {
				q, _ := parseQuery(message)
				return q.reply(codeSuccess, []netip.Addr{anAddress}, 5), ctx.Err()
			}
		})
		defer stop()
		started := time.Now()
		if answer := look(t, names, "a.direct.", dnsmessage.TypeA); len(answer.Answers) != 1 || time.Since(started) != localTime {
			t.Errorf("%v after %v", answer.RCode, time.Since(started))
		}
	})
}
