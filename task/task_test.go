package task

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// A3: a bug is reported, with the place of it, and ends nothing else.
func TestAPanicIsReported(t *testing.T) {
	type report struct {
		cause any
		stack string
	}
	reports := make(chan report, 1)
	group := NewGroup(func(cause any, stack []byte) { reports <- report{cause, string(stack)} })
	for what, run := range map[string]func(func()){
		"Go":    func(work func()) { group.Go(work) },
		"Do":    func(work func()) { group.Do(work) },
		"After": func(work func()) { group.After(time.Millisecond, work) },
		"When": func(work func()) {
			ctx, cancel := context.WithCancel(t.Context())
			group.When(ctx, work)
			cancel()
		},
	} {
		run(func() { panic("a bug") })
		if got := <-reports; got.cause != "a bug" || !strings.Contains(got.stack, "task_test.go") {
			t.Errorf("%s: reported %v at\n%s", what, got.cause, got.stack)
		}
	}
	group.Wait()
}

// What is to end with something ends after Close too, and not if it is taken
// back.
func TestWhen(t *testing.T) {
	group := NewGroup(func(cause any, _ []byte) { t.Error(cause) })
	group.Close()
	ctx, cancel := context.WithCancel(t.Context())
	ran := make(chan struct{})
	group.When(ctx, func() { close(ran) })
	if !group.When(ctx, func() { t.Error("ran, though it was taken back") })() {
		t.Error("it can't be taken back")
	}
	cancel()
	<-ran
}

func TestWaitWaitsForAllAndCloseLetsNoneStart(t *testing.T) {
	group := NewGroup(func(cause any, _ []byte) { t.Error(cause) })
	var ended atomic.Int32
	for range 10 {
		group.Go(func() {
			time.Sleep(10 * time.Millisecond)
			// Work may start more work until the group is closed.
			group.Go(func() { ended.Add(1) })
			ended.Add(1)
		})
	}
	group.Wait()
	if ended.Load() != 20 {
		t.Errorf("%d of 20 had ended", ended.Load())
	}
	group.Close()
	if group.Go(func() { t.Error("ran after Close") }) || group.Do(func() { t.Error("ran after Close") }) {
		t.Error("Go said it runs after Close")
	}
	group.After(0, func() { t.Error("ran after Close") })
	time.Sleep(10 * time.Millisecond)
	group.Wait()
}
