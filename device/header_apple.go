//go:build darwin

package device

import "golang.org/x/sys/unix"

// headerSize is the address family that Apple puts before every packet, as a
// number of 4 bytes, the highest first.
const headerSize = 4

func putHeader(frame []byte) {
	family := byte(unix.AF_INET)
	if frame[Headroom]>>4 == 6 {
		family = unix.AF_INET6
	}
	copy(frame[Headroom-headerSize:], []byte{0, 0, 0, family})
}
