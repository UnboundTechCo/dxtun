//go:build (linux && !android) || windows

package dxtun

import (
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/UnboundTechCo/dxtun/owner"
	"github.com/UnboundTechCo/dxtun/split"
)

// TestMeasureGames gives the numbers for games in docs/performance.md:
//
//	DXTUN_MEASURE=1 go test -run TestMeasureGames -v .
func TestMeasureGames(t *testing.T) {
	if os.Getenv("DXTUN_MEASURE") == "" {
		t.Skip("DXTUN_MEASURE is not set")
	}
	w := newWorldOf(t, 9000, func(c *Config) { // as on a desktop
		c.Own = split.NewApps([]string{"core"}, false, nil)
		c.Owner = owner.New().Find
	}, games{})
	const during = 6 * time.Second
	play := func(what string) { t.Logf("%s: %s", what, w.match(t, during)) }
	play("alone")
	for _, conns := range []int{1, 8} {
		speed := make(chan float64)
		go func() { speed <- w.phone.Download(t, conns, during+time.Second) }()
		play(fmt.Sprintf("beside a download, connections: %d", conns))
		t.Logf("which had %.1f Gbit/s", <-speed/1000)
	}
	stop := busyProcessors(t)
	play("beside a program that needs every processor")
	if getAhead(t) {
		play("beside it, with the priority that adapter.Options.Ahead gives")
	}
	stop()
	for _, datagrams := range []int{50, 100, 200, 400} {
		w.video(t, datagrams)
	}
}

// match plays for a while: 128 times a second a datagram goes to a server and
// comes back. It tells how long they took.
func (w *world) match(t testing.TB, during time.Duration) string {
	t.Helper()
	const pace = time.Second / 128
	conn, count := w.talk(t, "192.0.2.1:7"), int(during/pace)
	sent, came := make([]atomic.Int64, count), make(chan []time.Duration)
	conn.SetDeadline(time.Now().Add(during + soon))
	go func() {
		var took []time.Duration
		defer func() { came <- took }()
		buffer := make([]byte, 2000)
		for len(took) < count {
			if _, err := conn.Read(buffer); err != nil {
				return
			}
			took = append(took, precise()-time.Duration(sent[binary.BigEndian.Uint32(buffer)].Load()))
		}
	}()
	next, datagram := time.NewTicker(pace), make([]byte, 120)
	defer next.Stop()
	for number := range count {
		<-next.C
		binary.BigEndian.PutUint32(datagram, uint32(number))
		sent[number].Store(int64(precise()))
		conn.Write(datagram)
	}
	time.Sleep(200 * time.Millisecond)
	conn.SetReadDeadline(time.Now())
	took := <-came
	if len(took) == 0 {
		return "nothing came back"
	}
	slices.Sort(took)
	of := func(share float64) time.Duration {
		return took[int(share*float64(len(took)-1))].Round(time.Microsecond)
	}
	return fmt.Sprintf("half %v, 95%% %v, 99%% %v, longest %v, %d of %d lost", of(.5), of(.95), of(.99), of(1), count-len(took), count)
}

// video has a server send 60 frames a second, each of them at once.
func (w *world) video(t testing.TB, datagrams int) {
	t.Helper()
	const size, frames = 1200, 60
	conn, before := w.talk(t, fmt.Sprintf("192.0.2.1:%d", portFrames)), w.phone.Received.Load()
	for range frames {
		conn.Write(frame(datagrams, size))
		time.Sleep(time.Second / 60)
	}
	time.Sleep(200 * time.Millisecond)
	share := float64(w.phone.Received.Load()-before) / float64(datagrams*frames)
	t.Logf("video with frames of %d KB: %.1f%% lost", datagrams*size/1000, 100-100*share)
}

const isBusy = "DXTUN_BUSY"

// busyProcessors starts a program that needs every processor, as a game does.
func busyProcessors(t testing.TB) (stop func()) {
	t.Helper()
	program := exec.Command(os.Args[0], "-test.run", "^TestBusyProcessors$")
	program.Env = append(os.Environ(), isBusy+"=1")
	if err := program.Start(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	return func() { program.Process.Kill(); program.Wait() }
}

// TestBusyProcessors is that program. It ends by itself if nobody stops it.
func TestBusyProcessors(t *testing.T) {
	if os.Getenv(isBusy) == "" {
		t.Skip("only for busyProcessors")
	}
	for range runtime.NumCPU() {
		go func() {
			for {
			}
		}()
	}
	time.Sleep(20 * time.Second)
}
