package tunneltest

import (
	"crypto/rand"
	"io"
	"net"
	"time"
)

// Fault is a way for a proxy to go wrong.
type Fault int32

const (
	// NoFault is a proxy that works.
	NoFault Fault = iota
	// Silent takes connections and never answers, like one that lost its
	// server.
	Silent
	// BreaksOff ends each connection somewhere in its answer.
	BreaksOff
	// Babbles answers with bytes that mean nothing.
	Babbles
	// LosesUDP names a port for UDP where nobody listens.
	LosesUDP
)

// GoWrong has new connections meet a fault, until it is called again.
func (c *Core) GoWrong(how Fault) { c.fault.Store(int32(how)) }

// Silence is short for one of the faults.
func (c *Core) Silence(silent bool) {
	if silent {
		c.GoWrong(Silent)
	} else {
		c.GoWrong(NoFault)
	}
}

func (c *Core) goesWrong(how Fault) bool { return c.fault.Load() == int32(how) }

// answersWrong treats a new connection as the fault wants, if one does.
func (c *Core) answersWrong(conn net.Conn) bool {
	length := make([]byte, 1)
	rand.Read(length)
	switch Fault(c.fault.Load()) {
	case Silent:
		io.Copy(io.Discard, conn)
	case BreaksOff:
		whole := []byte{5, 0, 5, 0, 0, typeIPv4, 127, 0, 0, 1, 0, 0}
		conn.Write(whole[:int(length[0])%len(whole)])
	case Babbles:
		nonsense := make([]byte, 1+int(length[0]))
		rand.Read(nonsense)
		conn.Write(nonsense)
		io.Copy(io.Discard, conn)
	default:
		return false
	}
	return true
}

// Restart ends the proxy and has it listen again after pause, at the same port,
// like a core that moves on to another method.
func (c *Core) Restart(pause time.Duration) {
	c.Close()
	time.Sleep(pause)
	for range 500 {
		// A connection may have got the port meanwhile. It is free again soon.
		listener, err := net.Listen("tcp", c.address)
		if err != nil {
			time.Sleep(10 * time.Millisecond)
			continue
		}
		c.access.Lock()
		c.listener = listener
		c.access.Unlock()
		go c.serve(listener)
		return
	}
	panic("the port of the proxy is taken")
}

// Forget empties what Streams, Packets and Names tell.
func (c *Core) Forget() {
	c.access.Lock()
	defer c.access.Unlock()
	c.streams, c.packets, c.names = nil, nil, nil
}
