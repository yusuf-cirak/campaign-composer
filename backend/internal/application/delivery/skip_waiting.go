package delivery

import (
	"context"

	"go.uber.org/zap"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/obs"
)

// SkipWaiting finishes a cancellation: it skips everybody who still waits.
func (c *Canceller) SkipWaiting(ctx context.Context, id domain.CampaignID, channel domain.Channel) (err error) {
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
