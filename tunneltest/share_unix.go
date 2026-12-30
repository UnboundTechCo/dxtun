//go:build unix

package tunneltest

import (
	"syscall"

	"golang.org/x/sys/unix"
)

// share lets other sockets have the same port.
func share(_, _ string, conn syscall.RawConn) error {
	var err error
	failed := conn.Control(func(descriptor uintptr) {
		err = unix.SetsockoptInt(int(descriptor), unix.SOL_SOCKET, unix.SO_REUSEPORT, 1)
	})
	if failed != nil {
		return failed
	}
	return err
}
