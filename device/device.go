// Package device reads and writes the packets of a VPN interface.
package device

// Headroom is the room every frame has before its packet, for what a system
// puts there. Whoever makes a frame leaves it free.
const Headroom = 4

// MaxPacket is the largest IP packet there is.
const MaxPacket = 65535

// Device is a VPN interface. What goes through are whole IP packets.
type Device interface {
	// Read waits for packets and reads as many as there are, each into one
	// of frames, after its Headroom. It gives the parts of frames that are
	// the packets, in a slice that is good until the next Read. Only one
	// goroutine may read. After Close it fails with os.ErrClosed.
	Read(frames [][]byte) (packets [][]byte, err error)
	// Write hands the packet that follows the Headroom of frame to the
	// system. One the system has no room for is dropped, as on any network.
	// Any number of goroutines may write.
	Write(frame []byte) error
	// Close ends Read and Write. Once it returns, neither uses the
	// interface any more.
	Close() error
}
