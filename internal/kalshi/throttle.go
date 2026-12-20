package kalshi

import (
	"context"
	"errors"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

var ErrLimited = errors.New("Kalshi rate limit reached. Wait before trying again")

// Shared by concurrent calls in one server. Reserve at least half the nominal
// default-cost read budget for other clients, and never burst or auto-retry.
type throttle struct {
	pace  *rate.Limiter
	mu    sync.Mutex
	until time.Time
	delay time.Duration
}

func readRate(tokensPerSecond int) rate.Limit {
	rps := rate.Limit(5)
	if tokensPerSecond > 0 {
		rps = min(rps, rate.Limit(tokensPerSecond)/20)
	}
	return rps
}

func newThrottle() *throttle {
	return &throttle{pace: rate.NewLimiter(readRate(0), 1)}
}

func (t *throttle) wait(ctx context.Context) error {
	if err := t.pace.Wait(ctx); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return context.DeadlineExceeded
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if time.Now().Before(t.until) {
		return ErrLimited
	}
	return nil
}

func (t *throttle) backoff() {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := time.Now()
	if now.Before(t.until) {
		return
	}
	if now.Sub(t.until) > time.Minute {
		t.delay = 0
	}
	t.delay = min(30*time.Second, max(time.Second, 2*t.delay))
	t.until = now.Add(t.delay)
}
