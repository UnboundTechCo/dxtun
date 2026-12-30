package names

import (
	"net/netip"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

var anAddress = netip.MustParseAddr("93.184.216.34")

// E1: IPv6 and HTTPS records are answered here, with nothing.
func TestNoIPv6(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &server{}
		names, stop := begin(t, s, nil)
		defer stop()
		for _, kind := range []dnsmessage.Type{dnsmessage.TypeAAAA, 64, 65} {
			if answer := look(t, names, "a.example.", kind); answer.RCode != dnsmessage.RCodeSuccess || len(answer.Answers) > 0 {
				t.Errorf("%v: %+v", kind, answer)
			}
		}
		if s.dialed > 0 {
			t.Error("the resolver was asked")
		}
	})
}

// E3, E5: a name goes to the resolver once, counts as long as it says, and its
// address is known by it.
func TestAnswersAreRemembered(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &server{}
		names, stop := begin(t, s, nil)
		defer stop()
		first := look(t, names, "A.Example.", dnsmessage.TypeA)
		time.Sleep(40 * time.Second)
		second := look(t, names, "a.eXample.", dnsmessage.TypeA)
		if first.Answers[0].Header.TTL != 100 || second.Answers[0].Header.TTL != 60 {
			t.Errorf("times to live: %d, then %d", first.Answers[0].Header.TTL, second.Answers[0].Header.TTL)
		}
		equal(t, "asked", s.names, []string{"A.Example."})
		time.Sleep(61 * time.Second)
		look(t, names, "a.example.", dnsmessage.TypeA)
		equal(t, "asked after its time", s.names, []string{"A.Example.", "a.example."})
		look(t, names, "b.example.", dnsmessage.TypeA)
		equal(t, "names", names.Of(anAddress), []string{"a.example", "b.example"})
		equal(t, "counted", s.counted, []bool{true, true, true})

		// H2: after a reset the answers are asked anew, the names stay known.
		names.Reset()
		look(t, names, "a.example.", dnsmessage.TypeA)
		if len(s.names) != 4 || len(names.Of(anAddress)) != 2 {
			t.Errorf("after a reset: asked %v, known %v", s.names, names.Of(anAddress))
		}
	})
}

func TestThoseWhoAskTheSameShareTheAnswer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &server{answer: func(number int, name string) *dnsmessage.Message {
			time.Sleep(time.Second)
			return addressed(number, name)
		}}
		names, stop := begin(t, s, nil)
		defer stop()
		var wait sync.WaitGroup
		for range 20 {
			wait.Go(func() {
				if answer := look(t, names, "a.example.", dnsmessage.TypeA); len(answer.Answers) != 1 {
					t.Errorf("%+v", answer)
				}
			})
		}
		wait.Wait()
		equal(t, "asked", s.names, []string{"a.example."})
	})
}

// "No such name" and a resolver's own failure reach the app as they are.
func TestOtherAnswersPass(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		code := dnsmessage.RCodeNameError
		s := &server{answer: func(int, string) *dnsmessage.Message {
			return &dnsmessage.Message{Header: dnsmessage.Header{RCode: code}}
		}}
		names, stop := begin(t, s, nil)
		defer stop()
		for _, code = range []dnsmessage.RCode{dnsmessage.RCodeNameError, dnsmessage.RCodeRefused} {
			if answer := look(t, names, "none.example.", dnsmessage.TypeA); answer.RCode != code {
				t.Errorf("got %v, want %v", answer.RCode, code)
			}
		}
	})
}

// E9: the leak test asks anew each time.
func TestLookupPassesTheMemory(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &server{}
		names, stop := begin(t, s, nil)
		defer stop()
		for range 2 {
			if err := names.Lookup(t.Context(), "leak.example."); err != nil {
				t.Error(err)
			}
		}
		equal(t, "asked", s.names, []string{"leak.example.", "leak.example."})
		if err := names.Lookup(t.Context(), "no..name"); err == nil {
			t.Error("an empty label was asked for")
		}
	})
}
