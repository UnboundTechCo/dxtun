// Package names answers the lookups (DNS) of the apps, and remembers which
// names the addresses in its answers belong to.
package names

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"sync"
	"time"

	"github.com/UnboundTechCo/dxtun/clock"
	"github.com/UnboundTechCo/dxtun/task"
)

// Options is what Names is made from. Every function may be called from many
// goroutines at once.
type Options struct {
	Tasks *task.Group
	// Dial opens a connection to the resolver through the proxy.
	Dial func(ctx context.Context) (net.Conn, error)
	// Direct tells which names are asked from the network the device is on,
	// with Local. When that fails, Plain sends the query to the resolver
	// itself, outside the tunnel, and gives what comes back.
	Direct func(name string) bool
	Local  func(ctx context.Context, name string) ([]netip.Addr, error)
	Plain  func(ctx context.Context, query []byte) ([]byte, error)
	// Asked is told of each lookup that went through the proxy, once it
	// ended by itself (I2), and Failed why one got no answer, whichever way
	// it went (I3).
	Asked  func(answered bool)
	Failed func(err error)
	Warn   func(message string)
	// Answers and Addresses are how many of each are remembered.
	Answers, Addresses int

	// age is clock.Age, but in a test.
	age func(then time.Time) time.Duration
}

// Names answers lookups.
type Names struct {
	options  Options
	ctx      context.Context
	stop     context.CancelFunc
	resolver *resolver
	answers  *memory[question, kept]
	known    *memory[netip.Addr, []string]

	access sync.Mutex
	asked  map[question]*asked
}

// kept is an answer in memory.
type kept struct {
	answer *answer
	since  time.Time
}

// asked is a lookup under way, for all who ask the same meanwhile.
type asked struct {
	done   chan struct{}
	answer *answer
	err    error
}

// New makes a Names.
func New(options Options) *Names {
	if options.age == nil {
		options.age = clock.Age
	}
	n := &Names{
		options: options,
		answers: newMemory[question, kept](options.Answers),
		known:   newMemory[netip.Addr, []string](options.Addresses),
		asked:   map[question]*asked{},
	}
	n.ctx, n.stop = context.WithCancel(context.Background())
	n.resolver = &resolver{tasks: options.Tasks, dial: options.Dial, warn: options.Warn, age: options.age, turn: make(chan struct{}, 1), now: newEra()}
	return n
}

// IsLookup tells whether message is one that Answer answers.
func IsLookup(message []byte) bool {
	_, ok := parseQuery(message)
	return ok
}

// Answer answers message, a lookup, always. Over UDP the answer is no longer
// than the app takes. It may take as long as a lookup does.
func (n *Names) Answer(message []byte, overUDP bool) []byte {
	q, ok := parseQuery(message)
	if !ok {
		return nil
	}
	found := n.find(q)
	if overUDP {
		return q.fit(found)
	}
	return found
}

func (n *Names) find(q query) []byte {
	if q.kind == kindAAAA || q.kind == kindHTTPS || q.kind == kindSVCB {
		return q.reply(codeSuccess, nil, 0) // E1
	}
	if have, found := n.answers.get(q.question); found {
		if age := n.options.age(have.since); age < have.answer.keep {
			return have.answer.to(q, age)
		}
	}
	a, err := n.once(q)
	if err != nil {
		return q.reply(codeFailure, nil, 0) // E4
	}
	return a.to(q, 0)
}

// once asks q, or waits for the answer if the same is being asked already.
func (n *Names) once(q query) (*answer, error) {
	n.access.Lock()
	under := n.asked[q.question]
	if under == nil {
		under = &asked{done: make(chan struct{})}
		n.asked[q.question] = under
		n.access.Unlock()
		defer func() {
			n.access.Lock()
			delete(n.asked, q.question)
			n.access.Unlock()
			close(under.done)
		}()
		under.err = errGaveUp
		under.answer, under.err = n.ask(n.ctx, q)
		if under.err == nil {
			n.remember(q, under.answer)
		}
		return under.answer, under.err
	}
	n.access.Unlock()
	<-under.done
	return under.answer, under.err
}

func (n *Names) ask(ctx context.Context, q query) (*answer, error) {
	direct, ask := q.name != "" && n.options.Direct(q.name), n.resolver.ask
	if direct {
		ask = n.askLocal
	}
	a, err := ask(ctx, q)
	if errors.Is(err, context.Canceled) || errors.Is(err, errGaveUp) {
		return a, err // what this side gave up says nothing about the way there
	}
	if !direct {
		n.options.Asked(err == nil)
	}
	if err != nil {
		n.options.Failed(err)
	}
	return a, err
}
