package delivery

import (
	"context"
	"time"

	"go.uber.org/zap"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/obs"
)

// settled is what a transaction did to one campaign channel, reported after the commit.
type settled struct {
	channel             domain.CampaignChannelState
	isCancelled         bool
	isClosed            bool
	isCampaignCompleted bool
}

// settle saves the new state of locked people together with their channel, and ends the channel and the
// campaign when nothing is left to do.
func settle(
	ctx context.Context, tx Tx, ch domain.CampaignChannel, before, after []domain.Delivery, now time.Time,
) (s settled, err error) {
	if err := count(ctx, tx, &ch, before, after); err != nil {
		return s, err
	}
	s.isClosed = ch.CloseIfDone(now)
	s.channel = ch.State()
	if err := tx.SaveDeliveries(ctx, after); err != nil {
		return s, err
	}
	if err := tx.SaveChannel(ctx, ch); err != nil || !s.isClosed {
		return s, err
	}
	s.isCampaignCompleted, err = completeCampaign(ctx, tx, s.channel.CampaignID, now)
	return s, err
}

// count moves the counters by what changed, and reads the stored ones if the channel can still end.
func count(ctx context.Context, tx Tx, ch *domain.CampaignChannel, before, after []domain.Delivery) error {
	if err := ch.Settle(before, after); err != nil || !ch.IsOpen() {
		return err
	}
	counts, err := tx.Counters(ctx, *ch)
	if err != nil {
		return err
	}
	ch.ReadCounters(counts)
	return nil
}

// endWaiting ends everybody still waiting in a channel, in steps short enough to let others in between.
func endWaiting(
	ctx context.Context, store Transactor, log *zap.Logger,
	id domain.CampaignID, channel domain.Channel, end func(domain.Delivery) domain.Delivery,
) (total int, err error) {
	const step = 5000
	for {
		var n int
		var saved settled
		err := store.Transact(ctx, func(tx Tx) (err error) {
			n, saved, err = endSome(ctx, tx, id, channel, step, end)
			return err
		})
		if err != nil {
			return total, err
		}
		saved.report(ctx, log)
		if total += n; n < step {
			return total, nil
		}
	}
}

func endSome(
	ctx context.Context, tx Tx, id domain.CampaignID, channel domain.Channel, limit int, end func(domain.Delivery) domain.Delivery,
) (n int, saved settled, err error) {
	ch, err := tx.LockChannel(ctx, id, channel)
	if err != nil {
		return 0, saved, err
	}
	people, err := tx.LockNextWaiting(ctx, id, channel, limit)
	if err != nil {
		return 0, saved, err
	}
	after := make([]domain.Delivery, len(people))
	for i, d := range people {
		after[i] = end(d)
	}
	saved, err = settle(ctx, tx, ch, people, after, time.Now())
	return len(people), saved, err
}

// completeCampaign follows a closed channel. Locking first lets the last two channels see each other.
func completeCampaign(ctx context.Context, tx Tx, id domain.CampaignID, now time.Time) (isCompleted bool, err error) {
	campaign, err := tx.LockCampaign(ctx, id)
	if err != nil {
		return false, err
	}
	channels, err := tx.CampaignChannels(ctx, id)
	if err != nil {
		return false, err
	}
	if !campaign.CompleteIfDone(channels, now) {
		return false, nil
	}
	return true, tx.SaveCampaign(ctx, campaign)
}

// pause is an interruption that made the channel wait longer than before.
type pause struct {
	channel   domain.Channel
	reason    domain.PauseReason
	wait      time.Duration
	campaigns []domain.CampaignID // everybody who waits for the channel now
}

// pauseChain returns nil when an older, longer pause stays.
func pauseChain(ctx context.Context, tx Tx, channel domain.Channel, why domain.Interruption) (*pause, error) {
	chain, now, err := tx.LockSendChain(ctx, channel)
	if err != nil {
		return nil, err
	}
	wait, isPaused := chain.Interrupt(why, now)
	if err := tx.SaveSendChain(ctx, chain); err != nil || !isPaused {
		return nil, err
	}
	campaigns, err := tx.SendingCampaigns(ctx, channel)
	return &pause{channel: channel, reason: why.Reason, wait: wait, campaigns: campaigns}, err
}

// report tells the story of the campaign.
func (s settled) report(ctx context.Context, log *zap.Logger) {
	campaign, channel := obs.Campaign(s.channel.CampaignID), obs.Channel(s.channel.Channel)
	if s.isCancelled {
		reason := string(*s.channel.CancelReason)
		obs.Event(obs.Tag(ctx, campaign, channel), log, "channel_cancelled", zap.String("reason", reason))
		obs.Count(ctx, obs.Cancellations, 1, "channel", string(s.channel.Channel), "reason", reason)
	}
	if s.isClosed && s.channel.Status == domain.ChannelCompleted {
		obs.Event(obs.Tag(ctx, campaign, channel), log, "channel_completed")
	}
	if s.isCampaignCompleted {
		obs.Event(obs.Tag(ctx, campaign), log, "completed")
	}
}

// report tells everybody who waits. There may be no pause.
func (p *pause) report(ctx context.Context, log *zap.Logger) {
	if p == nil {
		return
	}
	for _, id := range p.campaigns {
		obs.Event(obs.Tag(ctx, obs.Campaign(id), obs.Channel(p.channel)), log, "channel_paused",
			zap.String("reason", string(p.reason)), zap.Duration("for", p.wait))
	}
}
