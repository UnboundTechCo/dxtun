package dxtun

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"runtime/debug"
	"sync"

	"github.com/UnboundTechCo/dxtun/direct"
	"github.com/UnboundTechCo/dxtun/names"
	"github.com/UnboundTechCo/dxtun/proxy"
	"github.com/UnboundTechCo/dxtun/relay"
	"github.com/UnboundTechCo/dxtun/rules"
	"github.com/UnboundTechCo/dxtun/socket"
	"github.com/UnboundTechCo/dxtun/stack"
	"github.com/UnboundTechCo/dxtun/task"
)

// Tunnel is a tunnel that runs.
type Tunnel struct {
	config  Config
	limits  limits
	rules   rules.Rules
	proxy   proxy.Proxy
	direct  direct.Direct
	tasks   *task.Group
	journal *journal
	names   *names.Names
	stack   *stack.Stack
	relay   *relay.Relay
	memory  *memory // nil where the system sets no limit
	// datagrams are buffers for UDP, each with room for its headers.
	datagrams *socket.Buffers

	flows *opened // TCP connections
	talks *talks  // UDP sockets
	// lookups and pings have room for as many as may be under way at once.
	lookups, pings chan struct{}

	access sync.Mutex
	now    context.Context // ends with the next reset
	next   context.CancelFunc

	closing sync.Once
	err     error
	done    chan struct{}
}

// ErrBug says that a tunnel ended because of a bug in it, which
// Config.Crashed got.
var ErrBug = errors.New("a bug in the tunnel")

// Start starts a tunnel. When it fails, the device is closed. A bug that keeps
// it from starting is ErrBug, and Config.Crashed got it.
func Start(config Config) (*Tunnel, error) {
	if err := config.complete(); err != nil {
		if config.Device != nil {
			config.Device.Close()
		}
		return nil, err
	}
	t := newTunnel(config)
	if err := t.start(); err != nil {
		return nil, err
	}
	return t, nil
}

func newTunnel(config Config) *Tunnel {
	t := &Tunnel{
		config:  config,
		limits:  roomy,
		rules:   rules.Rules{Own: config.Own, DNS: config.DNS, Split: config.Split},
		proxy:   proxy.Proxy{Address: config.Proxy},
		direct:  direct.Direct{Prepare: config.Prepare},
		journal: &journal{write: config.Log},
		pings:   make(chan struct{}, pings),
		done:    make(chan struct{}),
	}
	if config.Small {
		t.limits = tight
	}
	t.tasks = task.NewGroup(t.crashed)
	t.now, t.next = context.WithCancel(context.Background())
	t.relay = relay.New(t.tasks, t.limits.copy, leftOver)
	t.datagrams = socket.NewBuffers(stack.Headroom + 1<<16)
	t.flows = newOpened(t.limits.connections)
	t.talks = newTalks(t, t.limits.talks)
	return t
}

// start brings up what runs. When that fails, by a bug too, nothing of the
// tunnel is left (A3).
func (t *Tunnel) start() (err error) {
	defer func() {
		if cause := recover(); cause != nil {
			t.crashed(cause, debug.Stack())
			err = ErrBug
		}
		if err != nil {
			t.end(err)
		}
	}()
	config := &t.config
	t.lookups = make(chan struct{}, t.limits.lookups)
	t.names = names.New(names.Options{
		Tasks: t.tasks,
		Dial: func(ctx context.Context) (net.Conn, error) {
			return t.proxy.Connect(ctx, config.Resolver)
		},
		Direct: t.rules.Split.LookUpDirect,
		Local:  config.LookUp,
		Plain: func(ctx context.Context, query []byte) ([]byte, error) {
			return t.direct.Ask(ctx, config.Resolver, query)
		},
		Asked: config.Watcher.Lookup, Warn: t.journal.warn,
		Failed:  func(err error) { t.journal.warn("a lookup got no answer: " + reason(err)) },
		Answers: t.limits.answers, Addresses: t.limits.addresses,
	})
	t.stack, err = stack.New(stack.Options{
		Tasks: t.tasks, Device: t.watchMemory(config.Device), MTU: config.MTU, Handler: (*handler)(t),
		Buffer: t.limits.window, Connections: t.limits.connections,
	})
	if err != nil {
		return err
	}
	t.stack.Start()
	return nil
}

// Reset ends the apps' connections and the one the lookups share, so that
// apps open new ones: over what the proxy is served by now (H2). A TCP
// connection that is open outside the tunnel stays, and so does the interface.
func (t *Tunnel) Reset() {
	t.access.Lock()
	before := t.next
	t.now, t.next = context.WithCancel(context.Background())
	t.access.Unlock()
	before()
	t.names.Reset()
	t.talks.reset()
	t.flows.cutProxied()
}

// Moved tells the tunnel that the device is on another network, so that UDP
// sockets that Prepare bound to the one before lead nowhere any more.
func (t *Tunnel) Moved() { t.talks.moved() }

// current ends with the next reset, or when the tunnel closes.
func (t *Tunnel) current() context.Context {
	t.access.Lock()
	defer t.access.Unlock()
	return t.now
}

// LookUp asks for name the way an app's lookup is asked, but always anew
// (E9).
func (t *Tunnel) LookUp(ctx context.Context, name string) error {
	return t.names.Lookup(ctx, name)
}

// NamesOf gives the names that were answered with address.
func (t *Tunnel) NamesOf(address netip.Addr) []string { return t.names.Of(address) }
