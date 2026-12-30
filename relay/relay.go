// Package relay moves the bytes between an app's connection and the one that
// was opened for it.
package relay

import (
	"net"
	"time"

	"github.com/UnboundTechCo/dxtun/socket"
	"github.com/UnboundTechCo/dxtun/task"
)

// App is an app's connection.
type App interface {
	net.Conn
	// Wait returns once Read has something to give, bytes or the end.
	Wait()
	// CloseWrite tells the app that nothing more comes.
	CloseWrite() error
	// Abort ends the connection at once, with a reset for the app.
	Abort()
}

// Relay moves bytes for any number of connections. They share its buffers, and
// a connection has one only while bytes move.
type Relay struct {
	tasks *task.Group
	// leftOver is how long a connection may stay silent once one side has
	// nothing more to send.
	leftOver time.Duration
	buffers  *socket.Buffers
}

// New makes a relay with buffers of the given size.
func New(tasks *task.Group, buffer int, leftOver time.Duration) *Relay {
	return &Relay{tasks: tasks, leftOver: leftOver, buffers: socket.NewBuffers(buffer)}
}

// Count is told how many bytes went one way.
type Count func(bytes int)
