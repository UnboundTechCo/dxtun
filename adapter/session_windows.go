package adapter

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/windows"
	"golang.zx2c4.com/wintun"

	"github.com/UnboundTechCo/dxtun/device"
)

// ringSize is how many bytes of packets may wait each way.
const ringSize = 8 << 20

// identity is the GUID of our interface. With the same one each time, Windows
// knows the network again instead of adding one more to its list.
var identity = guid(0x95f1a349, 0x8b1b, 0x45b6, 0xab5fbddb030deff8)

// session is the packets of an interface of the wintun driver.
type session struct {
	adapter *wintun.Adapter
	ring    wintun.Session
	ended   windows.Handle // an event that wakes Read
	packets [][]byte
	gate    device.Gate
}

// makeAdapter is wintun.CreateAdapter with an error where that one panics: when
// the library it finds is not the driver's.
func makeAdapter(name string) (adapter *wintun.Adapter, err error) {
	defer func() {
		if cause := recover(); cause != nil {
			err = fmt.Errorf("the wrong library: %v", cause)
		}
	}()
	return wintun.CreateAdapter(name, name, &identity)
}

func openSession(name string) (*session, error) {
	adapter, err := makeAdapter(name)
	if err != nil {
		return nil, fmt.Errorf("make the adapter: %w", err)
	}
	s := &session{adapter: adapter}
	if s.ring, err = adapter.StartSession(ringSize); err != nil {
		adapter.Close()
		return nil, fmt.Errorf("start the adapter: %w", err)
	}
	if s.ended, err = windows.CreateEvent(nil, 1, 0, nil); err != nil {
		s.ring.End()
		adapter.Close()
		return nil, err
	}
	return s, nil
}

func (s *session) Read(frames [][]byte) ([][]byte, error) {
	if !s.gate.Enter() {
		return nil, os.ErrClosed
	}
	defer s.gate.Leave()
	waitFor := []windows.Handle{s.ended, s.ring.ReadWaitEvent()}
	for {
		s.packets = s.packets[:0]
		for len(s.packets) < len(frames) {
			packet, err := s.ring.ReceivePacket()
			if errors.Is(err, windows.ERROR_NO_MORE_ITEMS) {
				break
			}
			if err != nil {
				return nil, err
			}
			room := frames[len(s.packets)][device.Headroom:]
			s.packets = append(s.packets, room[:copy(room, packet)])
			s.ring.ReleaseReceivePacket(packet)
		}
		if len(s.packets) > 0 {
			return s.packets, nil
		}
		switch event, err := windows.WaitForMultipleObjects(waitFor, false, windows.INFINITE); {
		case err != nil:
			return nil, err
		case event == windows.WAIT_OBJECT_0:
			return nil, os.ErrClosed
		}
	}
}

func (s *session) Write(frame []byte) error {
	size := len(frame) - device.Headroom
	if size <= 0 {
		return nil
	}
	if !s.gate.Enter() {
		return os.ErrClosed
	}
	defer s.gate.Leave()
	packet, err := s.ring.AllocateSendPacket(size)
	if errors.Is(err, windows.ERROR_BUFFER_OVERFLOW) {
		return nil // no room: it is lost, as on every network
	}
	if err != nil {
		return err
	}
	copy(packet, frame[device.Headroom:])
	s.ring.SendPacket(packet)
	return nil
}

// Close ends Read and Write. The interface is gone then, with its addresses
// and routes.
func (s *session) Close() error {
	if !s.gate.Shut() {
		return nil
	}
	windows.SetEvent(s.ended)
	s.gate.Wait()
	s.ring.End()
	windows.CloseHandle(s.ended)
	return s.adapter.Close()
}
