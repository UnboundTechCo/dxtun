package dxtun

import "time"

// limits are the numbers a tunnel keeps to.
type limits struct {
	// connections and talks are how many TCP connections and UDP sockets of
	// apps there are at once. One more ends the one that was silent longest.
	connections, talks int
	// window is what a TCP connection holds each way at most, and copy the
	// size of the buffers that bytes are copied with.
	window, copy int
	// waiting is how many bytes of datagrams a socket may have wait while its way
	// is opened or full. The first few always may.
	waiting int
	// lookups is how many are under way at once.
	lookups int
	// answers and addresses are how many of each the lookups remember.
	answers, addresses int
}

var (
	roomy = limits{connections: 4096, talks: 1024, window: 512 << 10, copy: 32 << 10, waiting: 128 << 10, lookups: 1024, answers: 1024, addresses: 4096}
	tight = limits{connections: 512, talks: 256, window: 128 << 10, copy: 16 << 10, lookups: 256, answers: 512, addresses: 2048}
)

const (
	// openWithin is how long a connection may take to come about. The app
	// waits as it would without us, and usually gives up before.
	openWithin = 30 * time.Second
	// acceptWithin is how long an app may take to answer when it is connected.
	// It is on this device, so it answers at once or never.
	acceptWithin = 10 * time.Second
	// leftOver is how long a connection may be silent once one side is done.
	leftOver = time.Minute
	// nameWithin is how long the first bytes of a connection are waited for
	// when its name decides where it goes.
	nameWithin = 300 * time.Millisecond
	// withoutUDP is how long a proxy that carries no UDP is not asked again.
	withoutUDP = 30 * time.Second
	// early is how many datagrams of a socket always may wait while its way is
	// opened. Besides its payload, one that waits takes perDatagram bytes.
	early       = 64
	perDatagram = 64
	// pings is how many pings are under way at once, and pingWithin how long
	// each may be.
	pings      = 32
	pingWithin = 10 * time.Second
	// closeWithin is how long Close waits at most.
	closeWithin = 5 * time.Second
	// leastQuiet is the shortest that quiet gives.
	leastQuiet = 30 * time.Second
	// scarce is how much memory has to be left where the system sets a limit.
	// The core around the tunnel takes some too, and can't say how much. When
	// new connections would leave less than plenty, others end that nobody
	// needs. When they would leave less than least, they wait.
	scarce = 8 << 20
	plenty = 12 << 20
	least  = 6 << 20
	// lookEach is how often that is looked at while packets come or somebody
	// waits, and restAfter how long to wait with it after something was done.
	lookEach  = 250 * time.Millisecond
	restAfter = time.Second
	// letGo is how long the core may take to give back its part of connections
	// that were ended. Xray keeps the other half of one for a second. While
	// somebody waits it is seen sooner, and half of that is enough.
	letGo = 3 * time.Second
	// forOne is what a connection may take until it had its first answer, most
	// of it in the core: with Xray and TLS it keeps 110 KB, and the first ones
	// cost more than twice as much. few get in however little is left.
	forOne = 256 << 10
	few    = 16
	// finished is how long a connection was idle when nobody needs it any more,
	// and patience how much longer that takes while its app waits for an answer:
	// on a slow network that may take some seconds. The longer a new one waits
	// for memory, the sooner nobody needs the others, by up to hurry. Who waits
	// for an answer keeps all of that time.
	finished = 3 * time.Second
	patience = 2 * time.Second
	hurry    = 2 * time.Second
	// lookAgain is how often somebody looks for room while some wait.
	lookAgain = 50 * time.Millisecond
)

// quiet is how long a UDP socket of an app may be silent before its way out
// closes. RFC 4787 asks for five minutes, and allows less for ports with a
// known use: QUIC moves on to a new way by itself, and an NTP exchange is over
// after one answer.
func quiet(port uint16) time.Duration {
	switch port {
	case 443:
		return time.Minute
	case 123:
		return leastQuiet
	}
	return 5 * time.Minute
}
