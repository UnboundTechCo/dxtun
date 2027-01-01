package names

import (
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

// E6: a name that no connection answers in time, like one whose own servers
// are down, holds the new connection no longer than a lookup may wait. A
// lookup that stalled on the silent shared connection meanwhile is asked
// there next, instead of waiting out its 10 seconds.
func TestANameNoneAnswersHoldsNoOtherLookup(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		silent := 0
		s := &server{answer: func(conn int, name string) *dnsmessage.Message {
			if conn == silent || name == "unanswered.example." {
				return nil
			}
			return addressed(conn, name)
		}}
		names, stop := begin(t, s, nil)
		defer stop()
		look(t, names, "a.example.", dnsmessage.TypeA)
		silent = 1
		var unanswered sync.WaitGroup
		defer unanswered.Wait()
		unanswered.Go(func() { look(t, names, "unanswered.example.", dnsmessage.TypeA) })

		time.Sleep(time.Second)
		started := time.Now()
		if answer := look(t, names, "b.example.", dnsmessage.TypeA); len(answer.Answers) != 1 || time.Since(started) > 2*leastPatience {
			t.Errorf("behind a name none answers: %v after %v", answer.RCode, time.Since(started))
		}
	})
}
