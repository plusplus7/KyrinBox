package hosting

import (
	"context"
	"testing"
	"time"
)

func TestCleanupSchedulerRunsAndStops(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	called := make(chan time.Time, 1)
	done := make(chan struct{})
	go func() {
		RunCleanup(ctx, time.Millisecond, func(now time.Time) error {
			select {
			case called <- now:
			default:
			}
			return nil
		}, nil)
		close(done)
	}()
	select {
	case now := <-called:
		if time.Since(now) > time.Second {
			t.Fatal("stale cleanup instant")
		}
	case <-time.After(time.Second):
		cancel()
		t.Fatal("cleanup never scheduled")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("cleanup did not stop")
	}
}
