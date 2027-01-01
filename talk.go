package dxtun

import (
	"bytes"
	"context"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"

	"github.com/UnboundTechCo/dxtun/clock"
	"github.com/UnboundTechCo/dxtun/rules"
	"github.com/UnboundTechCo/dxtun/socket"
)

// talk is the UDP of one app socket. It has one way out for everyone it talks
// to, so that calls and games work (D4), but for the servers that are apart.
type talk struct {
	parties
	tunnel *Tunnel
	ctx    context.Context // ends with the talk
	stop   context.CancelFunc
	moved  clock.Last  // when a datagram went by last
	given  atomic.Bool // whether that one was for the app
	inLine atomic.Bool // set while it waits for memory
	exits  exits

	access sync.Mutex
	over   bool
	// waiting are datagrams whose way is not known, not open yet or full, and
	// size is what they take. sending is set while a goroutine takes care of them.
	waiting []datagram
	size    int
	sending bool
	paths   map[netip.AddrPort]*path
	quiet   time.Duration // how long the talk may be silent
	watch   *time.Timer
}

// datagram is one that an app sent.
type datagram struct {
	destination netip.AddrPort
	payload     []byte
	// late stands for none: the time to find out the name is over.
	late bool
}

const mostPaths = 4096

func newTalk(tunnel *Tunnel, between parties) *talk {
	k := &talk{parties: between, tunnel: tunnel, moved: clock.Now(), paths: map[netip.AddrPort]*path{}, quiet: leastQuiet}
	k.exits.sendNow = socket.Send
	k.ctx, k.stop = context.WithCancel(tunnel.current())
	k.watch = tunnel.tasks.After(k.quiet, k.look)
	return k
}

// Idle is how long no datagram went by. A talk that waits for memory takes none,
// so nobody has to end it.
func (k *talk) Idle() time.Duration {
	if k.inLine.Load() {
		return 0
	}
	return k.moved.Ago()
}

// Waits tells whether the app sent the last datagram.
func (k *talk) Waits() bool { return !k.given.Load() }

// take sends a datagram at once when its way is known and open, and otherwise
// has it wait for that. It answers false when the talk is over.
func (k *talk) take(destination netip.AddrPort, payload []byte) bool {
	k.moved.Again()
	k.given.Store(false)
	k.access.Lock()
	defer k.access.Unlock()
	if k.over {
		return false
	}
	p := k.paths[destination]
	if p == nil || !p.settled || k.sending || !k.send(p.way, destination, payload) {
		k.wait(datagram{destination: destination, payload: bytes.Clone(payload)})
	}
	return true
}

// wait has next wait for its turn. The caller holds the lock.
func (k *talk) wait(next datagram) {
	// When there are too many it is lost, unless others wait for it: those that
	// are held as long as their name may still come. Small ones may be many: a
	// list of servers asks hundreds at once.
	size := len(next.payload) + perDatagram
	if len(k.waiting) < early || k.size+size <= k.tunnel.limits.waiting || next.late {
		k.waiting, k.size = append(k.waiting, next), k.size+size
	}
	if !k.sending {
		k.sending = k.tunnel.tasks.Go(k.sendWaiting)
	}
}

// send sends a datagram on way, if that is open and has room.
func (k *talk) send(way rules.Way, destination netip.AddrPort, payload []byte) bool {
	if way == rules.Refuse {
		k.tunnel.stack.Refuse(k.source, destination)
		return true
	}
	return k.exits.send(way, destination, payload)
}

// sendWaiting sends what waits, one after the other, and does what each needs
// for that, which may take time. They are all from one socket, so the program that
// it belongs to is looked for only once.
func (k *talk) sendWaiting() {
	app, known := "", false
	for {
		k.access.Lock()
		if k.over || len(k.waiting) == 0 {
			k.sending, k.waiting, k.size = false, nil, 0
			k.access.Unlock()
			return
		}
		next := k.waiting[0]
		k.waiting, k.size = k.waiting[1:], k.size-len(next.payload)-perDatagram
		p := k.path(next.destination)
		k.access.Unlock()

		ready := p.held
		if !next.late {
			ready = append(ready, next.payload)
		}
		if !p.settled && !known {
			app, known = k.tunnel.owner("udp", k.source, next.destination), true
		}
		if !p.settled && !k.settle(p, next, app) {
			p.held = ready
			continue
		}
		p.held = nil
		if len(ready) > 0 {
			k.sendAll(p.way, next.destination, ready)
		}
	}
}

// path gives what is known about destination. The caller holds the lock.
func (k *talk) path(destination netip.AddrPort) *path {
	p := k.paths[destination]
	if p == nil {
		if len(k.paths) >= mostPaths {
			clear(k.paths)
		}
		p = &path{}
		k.paths[destination] = p
		k.quiet = max(k.quiet, quiet(destination.Port()))
	}
	return p
}

// sendAll opens way if it isn't yet, and sends the payloads to destination.
// When it can't be opened, the app is told.
func (k *talk) sendAll(way rules.Way, destination netip.AddrPort, payloads [][]byte) {
	if err := k.open(way, destination); err != nil {
		k.tunnel.stack.Refuse(k.source, destination)
		return
	}
	for _, payload := range payloads {
		// What belongs into the tunnel never goes out this way (K4).
		if !k.send(way, destination, payload) && way == rules.Direct {
			k.exits.sendSlowly(destination, payload)
		}
	}
}

// look ends the talk once it was silent for long enough.
func (k *talk) look() {
	k.access.Lock()
	left := k.quiet - k.Idle()
	if !k.over && left > 0 {
		k.watch.Reset(left)
		k.access.Unlock()
		return
	}
	k.access.Unlock()
	k.Cut()
}

// Cut ends the talk. The app's next datagram starts a new one.
func (k *talk) Cut() {
	k.access.Lock()
	k.over = true
	k.watch.Stop()
	k.access.Unlock()
	k.stop()
	k.exits.close()
	k.tunnel.talks.remove(k)
}
