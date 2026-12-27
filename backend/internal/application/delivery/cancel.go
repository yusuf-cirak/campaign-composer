package delivery

import (
	"context"

	"go.uber.org/zap"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/obs"
)

type CancelStore interface {
	Campaign(ctx context.Context, id domain.CampaignID) (domain.Campaign, error)
	// CancelChannel stops the channel and queues Run in one step. A channel that was never started is an
	// ErrChannelStateChanged, one that is stopped already stays as it is.
	CancelChannel(ctx context.Context, id domain.CampaignID, channel domain.Channel) error
	// SkipWaiting skips everybody still waiting in a cancelled channel, in several transactions.
	SkipWaiting(ctx context.Context, id domain.CampaignID, channel domain.Channel) (int, error)
}

// Canceller stops a channel of a campaign for good.
type Canceller struct {
	store CancelStore
	log   *zap.Logger
}

func NewCanceller(store CancelStore, log *zap.Logger) *Canceller {
	return &Canceller{store: store, log: log}
}

// Cancel stops a channel of the owner's campaign. No batch is claimed once it has returned.
func (c *Canceller) Cancel(ctx context.Context, owner domain.OwnerID, id domain.CampaignID, channel domain.Channel) (err error) {
	ctx, span := obs.Start(ctx, "channel.stop", obs.Campaign(id), obs.Channel(channel))
	defer func() { obs.End(span, err) }()
	campaign, err := c.store.Campaign(ctx, id)
	if err != nil {
		return err
	}
	if campaign.OwnerID() != owner {
		return domain.ErrNotFound
	}
	return c.store.CancelChannel(ctx, id, channel)
}

// Run finishes a cancellation: it skips everybody who still waits.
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
