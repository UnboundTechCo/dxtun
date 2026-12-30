//go:build unix

package device

import (
	"errors"
	"fmt"
	"io"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

// descriptor is an interface that somebody else opened.
type descriptor struct {
	file    *os.File
	raw     syscall.RawConn
	attempt func(fd uintptr) (done bool)

	// The Read under way, for attempt.
	frames, packets [][]byte
	failure         error

	gate Gate
}

// Borrow works on the interface behind fd, which an app opened and keeps. It
// makes a copy of fd, so the app may close its own whenever it likes.
func Borrow(fd int) (Device, error) {
	if fd < 0 {
		return nil, errors.New("no descriptor")
	}
	own, err := unix.FcntlInt(uintptr(fd), unix.F_DUPFD_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("copy the descriptor: %w", err)
	}
	// Without this Go reads with a blocked thread that Close can't wake.
	if err := unix.SetNonblock(own, true); err != nil {
		unix.Close(own)
		return nil, fmt.Errorf("prepare the descriptor: %w", err)
	}
	d := &descriptor{file: os.NewFile(uintptr(own), "tunnel")}
	d.attempt = d.readWaiting
	if d.raw, err = d.file.SyscallConn(); err != nil {
		d.file.Close()
		return nil, fmt.Errorf("prepare the descriptor: %w", err)
	}
	return d, nil
}

func (d *descriptor) Read(frames [][]byte) ([][]byte, error) {
	if !d.gate.Enter() {
		return nil, os.ErrClosed
	}
	defer d.gate.Leave()
	d.frames, d.packets, d.failure = frames, d.packets[:0], nil
	if err := d.raw.Read(d.attempt); err != nil {
		return nil, os.ErrClosed // nothing else ends the wait
	}
	if len(d.packets) > 0 {
		return d.packets, nil // a failure comes again
	}
	return nil, d.failure
}

// readWaiting reads the packets that are there. When there is none, it asks to
// be called again.
func (d *descriptor) readWaiting(fd uintptr) (done bool) {
	for len(d.packets) < len(d.frames) {
		frame := d.frames[len(d.packets)]
		size, err := unix.Read(int(fd), frame[Headroom-headerSize:])
		switch {
		case err == unix.EINTR:
		case err == unix.EAGAIN:
			return len(d.packets) > 0
		case err != nil:
			d.failure = err
			return true
		case size == 0:
			d.failure = io.EOF
			return true
		case size > headerSize:
			d.packets = append(d.packets, frame[Headroom:Headroom-headerSize+size])
		}
	}
	return true
}

func (d *descriptor) Write(frame []byte) error {
	if len(frame) <= Headroom {
		return nil
	}
	if !d.gate.Enter() {
		return os.ErrClosed
	}
	defer d.gate.Leave()
	putHeader(frame)
	if _, err := d.file.Write(frame[Headroom-headerSize:]); err != nil && !noRoom(err) {
		return err
	}
	return nil
}

func (d *descriptor) Close() error {
	if !d.gate.Shut() {
		return nil
	}
	err := d.file.Close()
	d.gate.Wait()
	return err
}

// noRoom tells that the system can't take a packet right now.
func noRoom(err error) bool {
	return errors.Is(err, unix.ENOBUFS) || errors.Is(err, unix.EAGAIN) || errors.Is(err, unix.ENOMEM)
}
