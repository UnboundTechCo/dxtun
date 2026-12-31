//go:build unix

package dxtun

import (
	"context"
	"fmt"
	"math/rand/v2"
	"net/netip"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/UnboundTechCo/dxtun/split"
	"github.com/UnboundTechCo/dxtun/tunneltest"
)

// A storm: apps that come and go, break off, fall silent and send nonsense, a
// proxy that goes wrong in every way it can, resets and other networks, all at
// once. Nothing may get mixed up, everything works as soon as the proxy does
// again, and nothing is left behind (A3, D4, D5, H2, H6, I3). The small device has
// memory for 40 connections, so that new ones wait for others to end (J2).
//
// DXTUN_STORM says how long it lasts, such as 30m.
func TestStorm(t *testing.T) {
	during := 4 * time.Second
	if wanted := os.Getenv("DXTUN_STORM"); wanted != "" {
		var err error
		if during, err = time.ParseDuration(wanted); err != nil {
			t.Fatal(err)
		}
	} else if testing.Short() {
		t.Skip("takes some seconds")
	}
	for _, small := range []bool{false, true} { // with a split as well
		t.Run(fmt.Sprintf("small %v", small), func(t *testing.T) {
			s := &storm{t: t, counts: map[string]*[2]int{}, hello: tunneltest.QUICHello(t, strings.Repeat("long.", 40)+"example")}
			var core atomic.Pointer[tunneltest.Core]
			s.world = newWorld(t, func(c *Config) {
				if small {
					c.Left = func() int64 {
						open := 0
						if core := core.Load(); core != nil {
							open = core.Connections()
						}
						return least + int64(40-open)*forOne
					}
					s.home = home(t)
					c.Small = true
					c.Split = split.Split{Mode: split.Exclude, Names: []split.Names{listed{"direct.example": true}}}
					c.LookUp = func(context.Context, string) ([]netip.Addr, error) {
						return []netip.Addr{netip.MustParseAddrPort(s.home).Addr()}, nil
					}
				}
			})
			core.Store(s.core)
			s.core.Internet = named{}
			s.rage(during / 20)
			before := s.leftBehind()
			s.rage(during / 2 * 9 / 10)
			after := s.leftBehind()
			t.Logf("before %v, after %v, done: %s", before, after, s.done())
			if after.memory > before.memory+6<<20 || after.goroutines > before.goroutines+5 || after.files > before.files+3 {
				t.Errorf("something is left behind: %v at first, %v in the end\n%s", before, after, stacks())
			}
			for _, address := range []string{"192.0.2", "198.18", "2001:db8", "example"} { // I3
				if log := s.watched.log(); strings.Contains(log, address) {
					t.Errorf("the log names %s: %q", address, log)
				}
			}
		})
	}
}

// storm is a tunnel that has one.
type storm struct {
	*world
	t     *testing.T
	home  string   // a server on the network the device is on, "" without a split
	hello [][]byte // what a QUIC client says first

	access sync.Mutex
	counts map[string]*[2]int // what the apps did: how often it worked, and not
	left   []interface{ Close() error }
}

// rage lets the storm go, and looks in between whether everything works.
func (s *storm) rage(during time.Duration) {
	const atOnce = 24
	ctx, cancel := context.WithTimeout(s.t.Context(), during)
	defer cancel()
	var wait sync.WaitGroup
	defer wait.Wait()
	for range atOnce {
		wait.Go(func() {
			r := rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64()))
			for ctx.Err() == nil && !s.t.Failed() {
				app := apps[r.IntN(len(apps))]
				s.count(app.name, app.does(s, r))
				time.Sleep(r.N(100 * time.Millisecond))
			}
		})
	}
	for round := 0; ctx.Err() == nil && !s.t.Failed(); round++ {
		for bad := time.Now().Add(2 * time.Second); time.Now().Before(bad) && ctx.Err() == nil; {
			trouble[rand.IntN(len(trouble))](s)
			time.Sleep(rand.N(150 * time.Millisecond))
			if rand.IntN(4) == 0 {
				s.works()
				s.Reset()
				time.Sleep(rand.N(time.Second))
			}
		}
		s.calm(round%2 == 0)
	}
}

// trouble is what the proxy and the network do to the tunnel.
var trouble = []func(*storm){
	func(s *storm) { s.Reset() },
	func(s *storm) { s.Moved() },
	func(s *storm) { s.core.GoWrong(tunneltest.Silent) },
	func(s *storm) { s.core.GoWrong(tunneltest.BreaksOff) },
	func(s *storm) { s.core.GoWrong(tunneltest.Babbles) },
	func(s *storm) { s.core.GoWrong(tunneltest.LosesUDP) },
	func(s *storm) { s.core.WithoutUDP(rand.IntN(2) == 0) },
	func(s *storm) { s.core.Delay(rand.N(50 * time.Millisecond)) },
	func(s *storm) { s.core.CutConnections() },
	func(s *storm) { s.core.Restart(rand.N(50 * time.Millisecond)) },
}

func (s *storm) works() {
	s.core.GoWrong(tunneltest.NoFault)
	s.core.WithoutUDP(false)
	s.core.Delay(0)
}

// calm has the proxy work again, and checks that everything does: at once after
// a reset, and without one as soon as a lookup gives up a silent connection.
func (s *storm) calm(reset bool) {
	s.works()
	s.core.Forget()
	if reset {
		s.Reset()
	}
	within := 4 * time.Second
	if tunneltest.Racing {
		within *= 3
	}
	if s.memory != nil { // one more has to wait until others were silent for so long
		within += finished + patience - hurry
	}
	for _, app := range apps {
		if !app.always || app.name == "UDP" && !reset { // the proxy counts as one without UDP
			continue
		}
		started := time.Now()
		for r := rand.New(rand.NewPCG(1, 2)); !app.does(s, r); {
			if time.Since(started) > within {
				s.t.Errorf("%s doesn't work after %v, with a reset: %v", app.name, time.Since(started), reset)
				break
			}
		}
	}
	s.access.Lock()
	defer s.access.Unlock()
	for _, one := range s.left {
		one.Close()
	}
	s.left = nil
}

func (s *storm) count(name string, worked bool) {
	s.access.Lock()
	defer s.access.Unlock()
	if s.counts[name] == nil {
		s.counts[name] = new([2]int)
	}
	if worked {
		s.counts[name][0]++
	} else {
		s.counts[name][1]++
	}
}

func (s *storm) done() string {
	s.access.Lock()
	defer s.access.Unlock()
	var all []string
	for name, count := range s.counts {
		all = append(all, fmt.Sprintf("%s %d (%d failed)", name, count[0]+count[1], count[1]))
	}
	return strings.Join(all, ", ")
}
