package dxtun

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"slices"
	"time"

	"github.com/UnboundTechCo/dxtun/clock"
	"github.com/UnboundTechCo/dxtun/peek"
	"github.com/UnboundTechCo/dxtun/relay"
	"github.com/UnboundTechCo/dxtun/rules"
	"github.com/UnboundTechCo/dxtun/stack"
)

// Connect takes a new TCP connection of an app. The app is connected once we
// are, so it sees a "refused" of the other side as one.
func (h *handler) Connect(request *stack.Request) {
	t := (*Tunnel)(h)
	era := t.current()
	flow := rules.Flow{Destination: request.Destination, App: t.owner("tcp", request.Source, request.Destination)}
	var app *stack.Conn
	var first []byte
	if request.Destination.Port() == dnsPort && !t.rules.IsOwn(flow.App) {
		if app = accept(era, request); app == nil {
			return
		}
		var lookups bool
		if first, lookups = t.answerOver(app); lookups {
			return
		}
	}
	refuse := func() {
		if app != nil {
			app.Abort()
		}
	}
	flow.Names = t.names.Of(request.Destination.Addr())
	way := t.rules.Decide(flow)
	if way == rules.Refuse {
		refuse()
		return
	}
	taken, err := t.waitForRoom(era)
	if err != nil {
		refuse()
		return
	}
	defer taken.leave()
	era, stop := context.WithCancel(era)
	defer stop()
	begun := &attempt{began: clock.Now(), stop: stop}
	t.flows.add(begun)
	defer t.flows.remove(begun)
	// What an app sends tells the name, and it only sends once it is connected.
	// And while it had to wait for memory, it may have given up.
	if app == nil && (way == rules.AskName || taken.waited) {
		if app = accept(era, request); app == nil {
			return
		}
	}
	if way == rules.AskName {
		first, flow.Names = readName(app, first)
		flow.Last = true
		way = t.rules.Decide(flow)
	}
	remote, sent, received, err := t.open(era, way, request.Destination)
	if err != nil {
		refuse()
		return
	}
	if app == nil {
		if app = accept(era, request); app == nil {
			remote.Close()
			return
		}
	}
	joined := t.relay.Flow(app, remote, sent, taken.watch(received))
	member := memberOf(joined, way)
	t.flows.remove(begun)
	t.flows.add(member)
	defer t.flows.remove(member)
	if era.Err() != nil {
		joined.Cut() // a reset came meanwhile, or begun was ended
	}
	joined.Run(first)
}

// attempt is a connection that isn't open yet.
type attempt struct {
	began clock.Last
	stop  context.CancelFunc
}

func (a *attempt) Idle() time.Duration { return a.began.Ago() }
func (a *attempt) Waits() bool         { return true }
func (a *attempt) Cut()                { a.stop() }

func accept(era context.Context, request *stack.Request) *stack.Conn {
	ctx, cancel := context.WithTimeout(era, acceptWithin)
	defer cancel()
	app, err := request.Accept(ctx)
	if err != nil {
		return nil // the app is gone
	}
	return app
}

// owner is the program behind a connection, where it matters.
func (t *Tunnel) owner(network string, source, destination netip.AddrPort) string {
	if !t.rules.NeedsApp() || t.config.Owner == nil {
		return ""
	}
	return t.config.Owner(network, source, destination)
}

// waitForRoom waits until there is memory for one more connection (J2).
func (t *Tunnel) waitForRoom(era context.Context) (*place, error) {
	ctx, cancel := context.WithTimeout(era, openWithin)
	defer cancel()
	return t.memory.enter(ctx)
}

// open opens the connection that goes on from here.
func (t *Tunnel) open(era context.Context, way rules.Way, destination netip.AddrPort) (remote *net.TCPConn, sent, received relay.Count, err error) {
	ctx, cancel := context.WithTimeout(era, openWithin)
	defer cancel()
	switch way {
	case rules.Proxy:
		sent, received = t.config.Watcher.Connection()
		remote, err = t.proxy.Connect(ctx, destination)
	case rules.Direct:
		sent, received = ignore, ignore
		remote, err = t.direct.Connect(ctx, destination)
	default:
		return nil, nil, nil, errRefused
	}
	if err != nil {
		t.note(way, err)
	}
	return remote, sent, received, err
}

var errRefused = errors.New("refused by the rules")

// serverFirst are ports where the server is the first to speak. Nothing the
// app says there comes before, so nobody waits for it.
var serverFirst = []uint16{21, 22, 25, 110, 143, 587, 3306}

// readName reads what the app sends first, until its name is found or none
// will come. first is what was read before.
func readName(app *stack.Conn, first []byte) (read []byte, names []string) {
	if slices.Contains(serverFirst, app.Destination.Port()) {
		return first, nil
	}
	app.SetReadDeadline(time.Now().Add(nameWithin))
	defer app.SetReadDeadline(time.Time{})
	buffer := make([]byte, 4<<10)
	for {
		name, state := peek.Stream(first)
		switch state {
		case peek.Found:
			return first, []string{name}
		case peek.None:
			return first, nil
		}
		size, err := app.Read(buffer)
		first = append(first, buffer[:size]...)
		if err != nil {
			return first, nil
		}
	}
}
