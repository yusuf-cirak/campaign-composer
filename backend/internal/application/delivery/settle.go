package delivery

import (
	"context"
	"slices"
	"time"

	"go.uber.org/zap"

	"smart-campaign-composer/internal/domain"
)

// settled is what a transaction did to one campaign channel, reported after the commit.
type settled struct {
	channel             domain.CampaignChannelState
	isCancelled         bool
	isClosed            bool
	isCampaignCompleted bool
}

// settle saves the new state of locked people together with their channel.
func settle(
	ctx context.Context, tx Tx, ch domain.CampaignChannel, before, after []domain.Delivery, now time.Time,
) (s settled, err error) {
	if err := ch.Settle(before, after); err != nil {
		return s, err
	}
	if err := tx.SaveDeliveries(ctx, after); err != nil {
		return s, err
	}
	return saveChannel(ctx, tx, ch, now)
}

// saveChannel has to follow the people. It ends the channel and the campaign when nothing is left to do.
func saveChannel(ctx context.Context, tx Tx, ch domain.CampaignChannel, now time.Time) (s settled, err error) {
	channels := []domain.CampaignChannel{ch}
	if err := readCounters(ctx, tx, channels); err != nil {
		return s, err
	}
	ch = channels[0]
	s.isClosed = ch.CloseIfDone(now)
	s.channel = ch.State()
	if err := tx.SaveChannels(ctx, ch); err != nil || !s.isClosed {
		return s, err
	}
	completed, err := completeCampaigns(ctx, tx, []domain.CampaignID{s.channel.CampaignID}, now)
	s.isCampaignCompleted = len(completed) > 0
	return s, err
}

// readCounters gives the channels that can still end their stored counters.
func readCounters(ctx context.Context, tx Tx, channels []domain.CampaignChannel) error {
	open := slices.DeleteFunc(slices.Clone(channels), func(ch domain.CampaignChannel) bool { return !ch.IsOpen() })
	if len(open) == 0 {
		return nil
	}
	counts, err := tx.Counters(ctx, open...)
	if err != nil {
		return err
	}
	for i := range channels {
		if channels[i].IsOpen() {
			channels[i].ReadCounters(counts[refOf(channels[i])])
		}
	}
	return nil
}

// endWaiting ends everybody still waiting in a channel, in steps short enough to let others in between.
func endWaiting(
	ctx context.Context, store Transactor, log *zap.Logger,
	id domain.CampaignID, channel domain.Channel, end domain.Ending,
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
	ctx context.Context, tx Tx, id domain.CampaignID, channel domain.Channel, limit int, end domain.Ending,
) (n int, saved settled, err error) {
	ch, err := tx.LockChannel(ctx, id, channel)
	if err != nil {
		return 0, saved, err
	}
	before, err := tx.EndWaiting(ctx, ch, end, limit)
	if err != nil {
		return 0, saved, err
	}
	ch.SettleAll(before, end)
	saved, err = saveChannel(ctx, tx, ch, time.Now())
	return ch.Settled(), saved, err
}

// completeCampaigns follows closed channels. Locking first lets the last two channels of a campaign see
// each other.
func completeCampaigns(
	ctx context.Context, tx Tx, ids []domain.CampaignID, now time.Time,
) (completed []domain.CampaignID, err error) {
	if len(ids) == 0 {
		return nil, nil
	}
	campaigns, err := tx.LockCampaigns(ctx, ids...)
	if err != nil {
		return nil, err
	}
	all, err := tx.CampaignChannels(ctx, ids...)
	if err != nil {
		return nil, err
	}
	channels := map[domain.CampaignID][]domain.CampaignChannel{}
	for _, ch := range all {
		id := ch.State().CampaignID
		channels[id] = append(channels[id], ch)
	}
	var done []domain.Campaign
	for _, c := range campaigns {
		if c.CompleteIfDone(channels[c.ID()], now) {
			done, completed = append(done, c), append(completed, c.ID())
		}
	}
	if len(done) == 0 {
		return nil, nil
	}
	return completed, tx.SaveCampaigns(ctx, done...)
}

// pause is an interruption that made the channel wait longer than before.
type pause struct {
	channel   domain.Channel
	reason    domain.PauseReason
	cause     string // what the provider did
	failures  int    // in a row, this one included
	wait      time.Duration
	jitter    time.Duration       // the part of wait that was drawn
	campaigns []domain.CampaignID // everybody who waits for the channel now
}

// pauseChain returns nil when an older, longer pause stays.
func pauseChain(
	ctx context.Context, tx Tx, channel domain.Channel, why domain.Interruption, cause string,
) (*pause, error) {
	chain, now, err := tx.LockSendChain(ctx, channel)
	if err != nil {
		return nil, err
	}
	wait, isPaused := chain.Interrupt(why, now)
	if err := tx.SaveSendChain(ctx, chain); err != nil || !isPaused {
		return nil, err
	}
	campaigns, err := tx.SendingCampaigns(ctx, channel)
	failures := chain.State().Failures
	return &pause{
		channel: channel, reason: why.Reason, cause: cause, failures: failures,
		wait: wait, jitter: wait - why.Backoff(failures), campaigns: campaigns,
	}, err
}
