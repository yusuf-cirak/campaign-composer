// Package retry computes how long to wait before something is tried again.
package retry

import (
	"math/rand/v2"
	"time"
)

// Backoff returns first after the first failure and doubles after every further one, up to longest.
func Backoff(first, longest time.Duration, failures int) time.Duration {
	wait := first
	for i := 1; i < failures && 0 < wait && wait < longest; i++ {
		wait *= 2
	}
	return min(wait, longest)
}

// WithJitter adds up to a quarter of the wait, 15 seconds at most, so that several processes do not try
// again at the same moment. It never shortens a wait: a time the other side named stays the least.
func WithJitter(wait time.Duration) time.Duration {
	const longest = 15 * time.Second
	return wait + rand.N(min(wait/4, longest)+1) //nolint:gosec // spreads load, guards nothing
}
