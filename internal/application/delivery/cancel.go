package delivery

import (
	"context"

	"go.uber.org/zap"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/obs"
)

type CancelStore interface {
	// SkipWaiting skips everybody still waiting in a cancelled channel, in several transactions.
	SkipWaiting(ctx context.Context, id domain.CampaignID, channel domain.Channel) (int, error)
}

// Canceller finishes a cancellation. The channel itself has stopped before.
type Canceller struct {
	store CancelStore
	log   *zap.Logger
}

func NewCanceller(store CancelStore, log *zap.Logger) *Canceller {
	return &Canceller{store: store, log: log}
}

func (c *Canceller) Run(ctx context.Context, id domain.CampaignID, channel domain.Channel) (err error) {
	ctx, span := obs.Start(ctx, "channel.cancel", obs.Campaign(id), obs.Channel(channel))
	defer func() { obs.End(span, err) }()
	n, err := c.store.SkipWaiting(ctx, id, channel)
	if err != nil {
		return err
	}
	c.log.Info("people skipped after a cancellation", obs.Ctx(ctx), zap.Int("people", n))
	return nil
}
