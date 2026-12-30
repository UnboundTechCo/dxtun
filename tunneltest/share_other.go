//go:build !unix

package tunneltest

import "syscall"

// share does nothing: Windows gives no port out twice.
func share(_, _ string, _ syscall.RawConn) error { return nil }
