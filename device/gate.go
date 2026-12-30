package device

import "sync"

// Gate lets the users of an interface in until it is closed. It then says when
// the last of them is out.
type Gate struct {
	access sync.Mutex
	users  sync.WaitGroup
	shut   bool
}

// Enter notes one more user, who calls Leave in the end. It answers false once
// the gate is shut.
func (g *Gate) Enter() bool {
	g.access.Lock()
	defer g.access.Unlock()
	if !g.shut {
		g.users.Add(1)
	}
	return !g.shut
}

// Leave notes that a user is done.
func (g *Gate) Leave() { g.users.Done() }

// Shut lets nobody in any more. It answers false if it was shut before.
func (g *Gate) Shut() bool {
	g.access.Lock()
	defer g.access.Unlock()
	was := g.shut
	g.shut = true
	return !was
}

// Wait waits until everyone is out.
func (g *Gate) Wait() { g.users.Wait() }
