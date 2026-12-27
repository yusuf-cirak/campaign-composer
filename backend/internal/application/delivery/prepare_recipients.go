package delivery

import (
	"context"
	"time"

	"go.uber.org/zap"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/obs"
)

type PrepareStore interface {
	Transactor
	// AbandonedPreparations finds queued campaigns whose job has given up.
	AbandonedPreparations(ctx context.Context) ([]domain.CampaignID, error)
	Campaign(ctx context.Context, id domain.CampaignID) (domain.Campaign, error)
	SaveCampaign(ctx context.Context, c domain.Campaign) (bool, error)
}

// Preparer turns a launched campaign into one delivery per person and channel.
type Preparer struct {
	store PrepareStore
	log   *zap.Logger
}

func NewPreparer(store PrepareStore, log *zap.Logger) *Preparer {
	return &Preparer{store: store, log: log}
}

// PrepareRecipients may run any number of times.
func (p *Preparer) PrepareRecipients(ctx context.Context, id domain.CampaignID) (err error) {
	ctx, span := obs.Start(ctx, "delivery.prepare", obs.Campaign(id))
	defer func() { obs.End(span, err) }()

	var c domain.Campaign
	var channels []domain.CampaignChannel
	if err := p.store.Transact(ctx, func(tx Tx) (err error) {
		c, channels, err = prepareRecipients(ctx, tx, id, time.Now())
		return err
	}); err != nil {
		return err
	}
	for _, channel := range channels {
		state := channel.State()
		ctx := obs.Tag(ctx, obs.Channel(state.Channel))
		obs.Event(ctx, p.log, "recipients_prepared", zap.Int64("target", state.Target))
		if !channel.IsOpen() {
			obs.Event(ctx, p.log, "channel_completed", zap.String("reason", "nobody_to_reach"))
		}
	}
	if c.Status() == domain.CampaignCompleted {
		obs.Event(ctx, p.log, "completed", zap.String("reason", "nobody_to_reach"))
	}
	return nil
}

// prepareRecipients writes everybody the campaign reaches and starts its channels. It returns nothing when
// the campaign is no longer queued: the work was done before.
func prepareRecipients(
	ctx context.Context, tx Tx, id domain.CampaignID, now time.Time,
) (c domain.Campaign, channels []domain.CampaignChannel, err error) {
	c, isQueued, err := tx.LockQueuedCampaign(ctx, id)
	if err != nil || !isQueued {
		return domain.Campaign{}, nil, err
	}
	targets, unique, err := tx.AddRecipients(ctx, c)
	if err != nil {
		return c, nil, err
	}
	for _, name := range c.State().Channels {
		channel := domain.NewCampaignChannel(id, name, targets[name], now)
		if err := tx.SaveChannel(ctx, channel); err != nil {
			return c, nil, err
		}
		channels = append(channels, channel)
	}
	c.StartSending(unique, channels, now)
	if err := tx.SaveCampaign(ctx, c); err != nil {
		return c, nil, err
	}
	for _, channel := range channels {
		if !channel.IsOpen() {
			continue
		}
		if err := tx.StartChain(ctx, channel.State().Channel); err != nil {
			return c, nil, err
		}
	}
	return c, channels, nil
}
