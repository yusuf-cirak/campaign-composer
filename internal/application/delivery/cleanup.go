// Package delivery sends launched campaigns and follows every message to its result.
package delivery

import (
	"context"
	"time"

	"smart-campaign-composer/internal/obs"
)

// keepFor is how long finished work stays readable row by row. The counters stay forever.
const keepFor = 7 * 24 * time.Hour

type CleanupStore interface {
	// DeleteOld removes at most limit deliveries of campaigns that finished before the time, and
	// at most limit webhook events processed before it. It reports whether anything was left.
	DeleteOld(ctx context.Context, before time.Time, limit int) (hasMore bool, err error)
}

// Cleanup deletes old rows in small steps, so no lock is held for long.
type Cleanup struct{ store CleanupStore }

func NewCleanup(store CleanupStore) *Cleanup { return &Cleanup{store: store} }

func (c *Cleanup) Run(ctx context.Context) (err error) {
	ctx, span := obs.Start(ctx, "delivery.cleanup")
	defer func() { obs.End(span, err) }()
	const step = 5000
	before := time.Now().Add(-keepFor)
	for {
		hasMore, err := c.store.DeleteOld(ctx, before, step)
		if err != nil || !hasMore {
			return err
		}
	}
}
