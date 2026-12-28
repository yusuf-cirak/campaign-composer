package delivery

import (
	"context"
	"time"

	"go.uber.org/zap"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/obs"
)

// Backlog is the work that is not finished yet.
type Backlog struct {
	// Open counts the people without a final result.
	Open map[domain.Channel]map[domain.DeliveryStatus]int64
	// OldestJob is how long the oldest job waits that could run.
	OldestJob time.Duration
	Chains    []domain.SendChainState
}

type BacklogStore interface {
	Backlog(ctx context.Context) (Backlog, error)
}

// Monitor publishes the backlog. Only one process may run it, or the numbers would add up.
type Monitor struct {
	store BacklogStore
	log   *zap.Logger
}

func NewMonitor(store BacklogStore, log *zap.Logger) *Monitor {
	return &Monitor{store: store, log: log}
}

// MonitorBacklog measures until ctx ends. A failed measurement keeps the last numbers.
func (m *Monitor) MonitorBacklog(ctx context.Context) error {
	const interval = 5 * time.Second
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if err := m.Measure(ctx); err != nil && ctx.Err() == nil {
			m.log.Warn("backlog not measured", zap.Error(err))
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

func (m *Monitor) Measure(ctx context.Context) error {
	const longest = 5 * time.Second
	ctx, cancel := context.WithTimeout(ctx, longest)
	defer cancel()
	b, err := m.store.Backlog(ctx)
	if err != nil {
		return err
	}
	for _, channel := range domain.Channels {
		for _, status := range domain.OpenStatuses {
			obs.OpenDeliveries.Record(ctx, b.Open[channel][status], obs.Labels("channel", string(channel), "status", string(status)))
		}
	}
	obs.OldestJob.Record(ctx, b.OldestJob.Seconds())
	for _, chain := range b.Chains {
		var until float64
		if chain.PausedUntil != nil {
			until = float64(chain.PausedUntil.Unix())
		}
		label := obs.Labels("channel", string(chain.Channel))
		obs.PausedUntil.Record(ctx, until, label)
		obs.ChannelFailures.Record(ctx, int64(chain.Failures), label)
	}
	return nil
}
