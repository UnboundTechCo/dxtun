package names

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"sync"
	"time"
)

// line is one connection to the resolver, on which any number of lookups ask
// at the same time (RFC 7766).
type line struct {
	conn net.Conn
	age  func(then time.Time) time.Duration

	access  sync.Mutex
	waiting map[uint16]*waiting
	last    uint16
	since   time.Time // when nobody waited any more
	idle    *time.Timer
	ended   bool
}

// waiting is a lookup that waits for its answer.
type waiting struct {
	query    query
	answered chan *answer // closed without one when the line ends
}

// lineIdle is how long a line without lookups stays open. The resolvers at
// 1.1.1.1 and 9.9.9.9 close one 10 seconds after its last lookup, measured in
// December 2026, and the rest is for the way there on a slow network.
const lineIdle = 8 * time.Second

var errLineEnded = errors.New("the connection to the resolver ended")

func newLine(conn net.Conn, r *resolver) *line {
	l := &line{conn: conn, age: r.age, waiting: map[uint16]*waiting{}, since: time.Now()}
	l.idle = r.tasks.After(lineIdle, l.end)
	return l
}

// read takes what the resolver answers until the line ends.
func (l *line) read() {
	reader := bufio.NewReader(l.conn)
	for {
		message, err := readMessage(reader)
		if err != nil {
			l.end()
			return
		}
		l.arrived(message)
	}
}

func (l *line) arrived(message []byte) {
	if len(message) < HeaderSize {
		return
	}
	l.access.Lock()
	defer l.access.Unlock()
	id := number(message, 0)
	asked := l.waiting[id]
	if asked == nil {
		return
	}
	if a, ok := parseAnswer(message, asked.query); ok {
		asked.answered <- a
		l.drop(id)
	}
}

// drop needs the lock.
func (l *line) drop(id uint16) {
	delete(l.waiting, id)
	if len(l.waiting) == 0 && !l.ended {
		l.since = time.Now()
		l.idle.Reset(lineIdle)
	}
}

// ask sends q and waits for its answer until ctx ends.
func (l *line) ask(ctx context.Context, q query) (*answer, error) {
	asked := &waiting{query: q, answered: make(chan *answer, 1)}
	id, err := l.add(asked)
	if err != nil {
		return nil, err
	}
	message := binary.BigEndian.AppendUint16(make([]byte, 0, 2+len(q.message)), uint16(len(q.message)))
	message = append(message, q.message...)
	binary.BigEndian.PutUint16(message[2:], id)
	// A connection that takes nothing for as long as a lookup lasts is dead.
	l.conn.SetWriteDeadline(time.Now().Add(lookupTime))
	if _, err := l.conn.Write(message); err != nil {
		l.end()
	}
	select {
	case a := <-asked.answered:
		if a == nil {
			return nil, errLineEnded
		}
		return a, nil
	case <-ctx.Done():
		l.access.Lock()
		defer l.access.Unlock()
		l.drop(id)
		return nil, ctx.Err()
	}
}

// add gives asked a number that no other lookup on the line has.
func (l *line) add(asked *waiting) (uint16, error) {
	l.access.Lock()
	defer l.access.Unlock()
	if l.ended || len(l.waiting) >= mostWaiting {
		return 0, errLineEnded
	}
	for l.last++; l.waiting[l.last] != nil; l.last++ {
	}
	l.waiting[l.last] = asked
	l.idle.Stop()
	return l.last, nil
}

// mostWaiting keeps the search for a free number short.
const mostWaiting = 1 << 12

// end closes the line. Who waits on it is told.
func (l *line) end() {
	l.access.Lock()
	defer l.access.Unlock()
	l.close()
}

// close needs the lock.
func (l *line) close() {
	if l.ended {
		return
	}
	l.ended = true
	l.idle.Stop()
	l.conn.Close()
	for _, asked := range l.waiting {
		close(asked.answered)
	}
	clear(l.waiting)
}

// over tells whether the line ended. While a device sleeps its timers stop, so
// a line may be older than it should be.
func (l *line) over() bool {
	l.access.Lock()
	defer l.access.Unlock()
	if len(l.waiting) == 0 && l.age(l.since) > lineIdle {
		l.close()
	}
	return l.ended
}

// readMessage reads one DNS message as TCP carries it: its size first
// (RFC 1035, section 4.2.2).
func readMessage(reader io.Reader) ([]byte, error) {
	var size [2]byte
	if _, err := io.ReadFull(reader, size[:]); err != nil {
		return nil, err
	}
	message := make([]byte, binary.BigEndian.Uint16(size[:]))
	_, err := io.ReadFull(reader, message)
	return message, err
}
