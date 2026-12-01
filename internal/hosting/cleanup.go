package hosting

import (
	"context"
	"time"
)

// RunCleanup schedules maintenance until shutdown. The caller controls the
// interval; production uses five minutes, while expiration checks are immediate.
func RunCleanup(ctx context.Context, interval time.Duration, clean func(time.Time) error, failed func()) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			if e := clean(now); e != nil && failed != nil {
				failed()
			}
		}
	}
}
