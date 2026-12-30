package dxtun

import (
	"bytes"
	"encoding/binary"
	"io"
	"net/netip"
	"time"

	"github.com/UnboundTechCo/dxtun/clock"
	"github.com/UnboundTechCo/dxtun/names"
	"github.com/UnboundTechCo/dxtun/stack"
)

const dnsPort = 53

// lookUp answers a lookup that an app sent as a datagram.
func (t *Tunnel) lookUp(source, destination netip.AddrPort, message []byte) {
	select {
	case t.lookups <- struct{}{}:
	default:
		return // an app asks again when no answer comes
	}
	message = bytes.Clone(message)
	started := t.tasks.Go(func() {
		defer func() { <-t.lookups }()
		if t.rules.Own != nil && t.rules.IsOwn(t.owner("udp", source, destination)) {
			t.talks.take(source, destination, message)
			return
		}
		answer := t.names.Answer(message, true)
		t.stack.Send(destination, source, append(make([]byte, stack.Headroom, stack.Headroom+len(answer)), answer...))
	})
	if !started {
		<-t.lookups
	}
}

const (
	// nextWithin is how long a connection for lookups stays open without one.
	nextWithin = 10 * time.Second
	lengthSize = 2
)

// lookupConn is an app's connection for lookups.
type lookupConn struct {
	*stack.Conn
	asked clock.Last
}

func (c *lookupConn) Cut()                { c.Abort() }
func (c *lookupConn) Idle() time.Duration { return c.asked.Ago() }
func (c *lookupConn) Waits() bool         { return true } // we answer or end it soon

// answerOver answers the lookups on an app's connection to port 53 (RFC 7766)
// until it ends. When the first thing the app sends is no lookup, it gives
// back what it read.
func (t *Tunnel) answerOver(app *stack.Conn) (first []byte, lookups bool) {
	conn := &lookupConn{Conn: app, asked: clock.Now()}
	t.flows.add(conn)
	defer t.flows.remove(conn)

	app.SetReadDeadline(time.Now().Add(nameWithin))
	first, message := readLookup(app)
	if message == nil {
		app.SetReadDeadline(time.Time{})
		return first, false
	}
	for message != nil {
		conn.asked.Again()
		answer := t.names.Answer(message, false)
		framed := binary.BigEndian.AppendUint16(make([]byte, 0, lengthSize+len(answer)), uint16(len(answer)))
		app.SetDeadline(time.Now().Add(nextWithin))
		if _, err := app.Write(append(framed, answer...)); err != nil {
			break
		}
		_, message = readLookup(app)
	}
	app.Close()
	return nil, true
}

// readLookup reads one lookup with its length before it. message is nil when
// something else came, and read is everything that did.
func readLookup(app io.Reader) (read, message []byte) {
	const begin = lengthSize + names.HeaderSize
	read = make([]byte, begin, 512)
	size, err := io.ReadFull(app, read)
	if err != nil || !names.MayBeLookup(read[lengthSize:]) {
		return read[:size], nil
	}
	whole := lengthSize + int(binary.BigEndian.Uint16(read))
	if whole < begin {
		return read, nil
	}
	read = append(read, make([]byte, whole-begin)...)
	size, err = io.ReadFull(app, read[begin:])
	if err != nil || !names.IsLookup(read[lengthSize:]) {
		return read[:begin+size], nil
	}
	return read, read[lengthSize:]
}
