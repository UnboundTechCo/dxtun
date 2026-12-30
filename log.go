package dxtun

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"sync"
	"syscall"
	"time"

	"github.com/UnboundTechCo/dxtun/direct"
	"github.com/UnboundTechCo/dxtun/proxy"
	"github.com/UnboundTechCo/dxtun/rules"
)

const (
	mostLines = 20
	eachTime  = time.Minute
)

// journal passes the warnings on, at most mostLines in eachTime, and tells how
// many it left out (I3).
type journal struct {
	write func(message string)

	access sync.Mutex
	since  time.Time
	lines  int
}

func (j *journal) warn(message string) {
	left, written := j.count()
	if left > 0 {
		j.write(fmt.Sprintf("%d warnings were left out", left))
	}
	if written {
		j.write(message)
	}
}

// count counts one more line, and tells whether it is written and how many were
// left out before. Nobody waits for a slow log here.
func (j *journal) count() (left int, written bool) {
	j.access.Lock()
	defer j.access.Unlock()
	if now := time.Now(); now.Sub(j.since) >= eachTime {
		left = j.lines - mostLines
		j.since, j.lines = now, 0
	}
	j.lines++
	return left, j.lines <= mostLines
}

// note warns when a connection could not be opened for a reason on this device.
// What the other side says is the app's to know.
func (t *Tunnel) note(way rules.Way, err error) {
	var refusal proxy.Refusal
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, errNoUDP), errors.Is(err, direct.ErrNoNetwork):
	case way == rules.Proxy && !errors.As(err, &refusal):
		t.journal.warn("no way through the proxy: " + reason(err))
	case errors.Is(err, direct.ErrNotPrepared):
		t.journal.warn("no way outside the tunnel: " + reason(err))
	}
}

// reason is why something failed, without the addresses and names that errors
// carry. What it does not know, it does not tell.
func reason(err error) string {
	var refusal proxy.Refusal
	var number syscall.Errno
	var timeout net.Error
	switch {
	case errors.As(err, &refusal):
		return refusal.Error()
	case errors.Is(err, direct.ErrNotPrepared):
		return direct.ErrNotPrepared.Error()
	case errors.As(err, &number):
		return number.Error()
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, os.ErrDeadlineExceeded), errors.As(err, &timeout) && timeout.Timeout():
		return "no answer in time"
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF), errors.Is(err, net.ErrClosed):
		return "the other side ended the connection"
	}
	return "unknown reason"
}
