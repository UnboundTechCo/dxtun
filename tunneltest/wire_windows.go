package tunneltest

import (
	"io"
	"os"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/UnboundTechCo/dxtun/device"
)

// Only Apple's systems put something before a packet.
func headerSize() int    { return 0 }
func family([]byte) byte { return 0 }

// newWire stands in for the VPN interface. Windows has no pair of sockets for
// packets, so this one is in memory. Like the driver's it wakes its reader with
// an event, and loses what finds no room.
func newWire(t testing.TB) (descriptor int, phone io.ReadWriter, open func() (device.Device, error)) {
	t.Helper()
	event := func() windows.Handle {
		handle, err := windows.CreateEvent(nil, 1, 0, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { windows.CloseHandle(handle) })
		return handle
	}
	up, down := &way{arrived: event()}, &way{arrived: event()}
	end := &phoneEnd{in: down, out: up, ended: event()}
	t.Cleanup(func() {
		end.gate.Shut()
		windows.SetEvent(end.ended)
		end.gate.Wait()
		up.end()
		down.end()
	})
	return -1, end, func() (device.Device, error) {
		ended, err := windows.CreateEvent(nil, 1, 0, nil)
		if err != nil {
			return nil, err
		}
		return &tunnelEnd{in: up, out: down, ended: ended}, nil
	}
}

// phoneEnd is the end of the apps' system.
type phoneEnd struct {
	in, out *way
	ended   windows.Handle
	gate    device.Gate
}

func (e *phoneEnd) Read(frame []byte) (int, error) {
	if !e.gate.Enter() {
		return 0, os.ErrClosed
	}
	defer e.gate.Leave()
	for {
		if size, there := e.in.take(frame); there {
			return size, nil
		}
		if !e.in.wait(e.ended) {
			return 0, os.ErrClosed
		}
	}
}

func (e *phoneEnd) Write(packet []byte) (int, error) {
	if !e.out.put(packet) {
		return 0, errFull
	}
	return len(packet), nil
}

var errFull = windows.ERROR_BUFFER_OVERFLOW

// full tells that the wire takes no packet right now, which a real interface
// answers by dropping it.
func full(err error) bool { return err == errFull }

// tunnelEnd is the tunnel's end, opened once.
type tunnelEnd struct {
	in, out *way
	ended   windows.Handle
	gate    device.Gate
	packets [][]byte
}

func (e *tunnelEnd) Read(frames [][]byte) ([][]byte, error) {
	if !e.gate.Enter() {
		return nil, os.ErrClosed
	}
	defer e.gate.Leave()
	for {
		e.packets = e.packets[:0]
		for len(e.packets) < len(frames) {
			frame := frames[len(e.packets)][device.Headroom:]
			size, there := e.in.take(frame)
			if !there {
				break
			}
			e.packets = append(e.packets, frame[:size])
		}
		if len(e.packets) > 0 {
			return e.packets, nil
		}
		if !e.in.wait(e.ended) {
			return nil, os.ErrClosed
		}
	}
}

func (e *tunnelEnd) Write(frame []byte) error {
	if len(frame) <= device.Headroom {
		return nil
	}
	if !e.gate.Enter() {
		return os.ErrClosed
	}
	defer e.gate.Leave()
	e.out.put(frame[device.Headroom:])
	return nil
}

func (e *tunnelEnd) Close() error {
	if !e.gate.Shut() {
		return nil
	}
	windows.SetEvent(e.ended)
	e.gate.Wait()
	return windows.CloseHandle(e.ended)
}
