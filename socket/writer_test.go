//go:build unix

package socket

import (
	"net"
	"os"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// A datagram that finds no room is lost. Whoever sends it never waits, since
// all other connections would wait along.
func TestAWriterNeverWaits(t *testing.T) {
	pair, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_DGRAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(pair[1])
	file := os.NewFile(uintptr(pair[0]), "pair")
	conn, err := net.FileConn(file)
	file.Close()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	writer, err := NewWriter(conn.(*net.UnixConn))
	if err != nil {
		t.Fatal(err)
	}
	started, datagram := time.Now(), make([]byte, 1000)
	for range 5000 { // many more than fit
		if err := writer.Send(datagram); err != nil {
			t.Fatal(err)
		}
	}
	if took := time.Since(started); took > time.Second {
		t.Errorf("it took %v", took)
	}
	if size, err := unix.Read(pair[1], make([]byte, 2000)); size != len(datagram) {
		t.Errorf("%d bytes arrived, %v", size, err)
	}
	conn.Close()
	if writer.Send(datagram) == nil {
		t.Error("sent on a closed socket")
	}
}
