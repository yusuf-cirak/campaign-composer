package delivery

import (
	"context"
	"errors"
	"time"

	"go.uber.org/zap"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/obs"
)

type CancelStore interface {
	Transactor
	Campaign(ctx context.Context, id domain.CampaignID) (domain.Campaign, error)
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
	var saved settled
	if err := c.store.Transact(ctx, func(tx Tx) (err error) {
		saved, err = cancelChannel(ctx, tx, id, channel, time.Now())
		return err
	}); err != nil {
		return err
	}
	saved.report(ctx, c.log)
	return nil
}

// cancelChannel stops the channel and queues the job that skips everybody still waiting. A channel that is
// stopped already stays as it is.
func cancelChannel(
	ctx context.Context, tx Tx, id domain.CampaignID, channel domain.Channel, now time.Time,
) (saved settled, err error) {
	ch, err := tx.LockChannel(ctx, id, channel)
	if errors.Is(err, domain.ErrNotFound) {
		return saved, domain.ErrChannelStateChanged
	}
	if err != nil {
		return saved, err
	}
	if isChanged, err := ch.CancelByUser(); err != nil || !isChanged {
		return saved, err
	}
	if saved, err = settle(ctx, tx, ch, nil, nil, now); err != nil {
		return saved, err
	}
	saved.isCancelled = true
	return saved, tx.SkipWaitingLater(ctx, id, channel)
}

// Run finishes a cancellation: it skips everybody who still waits.
func (c *Canceller) Run(ctx context.Context, id domain.CampaignID, channel domain.Channel) (err error) {
	ctx, span := obs.Start(ctx, "channel.cancel", obs.Campaign(id), obs.Channel(channel))
	defer func() { obs.End(span, err) }()
	n, err := endWaiting(ctx, c.store, c.log, id, channel, func(d domain.Delivery) domain.Delivery {
		return d.Skipped(domain.ChannelStopped)
	})
	if err != nil {
		return err
	}
	c.log.Info("people skipped after a cancellation", obs.Ctx(ctx), zap.Int("people", n))
	return nil
}
