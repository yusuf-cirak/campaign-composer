package delivery

import (
	"context"
	"maps"
	"slices"
	"time"

	"smart-campaign-composer/internal/domain"
)

// judge holds what results are judged with, besides the state they find.
type judge struct {
	codes Codes
	waits []time.Duration
	now   time.Time
}

// question is a batch the provider was asked about. It is empty for results that came by webhook.
type question struct {
	batch      domain.BatchID
	isAnswered bool
}

// change is what a transaction did to one campaign channel, reported after the commit.
type change struct {
	settled

	before  []domain.Delivery
	effects domain.ResultEffects
}

type appliedResults struct {
	changes []change
	missing []domain.DeliveryID // named by a result, but not ours
	closed  []domain.AddressBlock
	pauses  []*pause
}

// processEvents applies stored webhook events.
func processEvents(ctx context.Context, tx Tx, limit int, j judge) (taken int, applied appliedResults, err error) {
	events, err := tx.TakeEvents(ctx, limit)
	if err != nil || len(events) == 0 {
		return 0, applied, err
	}
	results := make([]domain.Result, len(events))
	for i, e := range events {
		results[i] = e.Result
	}
	applied, err = applyResults(ctx, tx, question{}, results, j)
	return len(events), applied, err
}

// applyResults is the only way of a result into the database, from a webhook and from a question. It
// changes several campaigns at once, so every table is finished for all of them before the next (D55).
func applyResults(
	ctx context.Context, tx Tx, asked question, results []domain.Result, j judge,
) (applied appliedResults, err error) {
	people := make([]domain.DeliveryID, len(results))
	unseen := make(map[domain.DeliveryID]bool, len(results))
	for i, r := range results {
		people[i], unseen[r.Delivery] = r.Delivery, true
	}
	channels, err := tx.LockChannels(ctx, asked.batch, people)
	if err != nil {
		return applied, err
	}
	if len(channels) == 0 {
		applied.missing = slices.Collect(maps.Keys(unseen))
		return applied, nil
	}
	reported, err := tx.LockReported(ctx, asked.batch, people)
	if err != nil {
		return applied, err
	}
	before := map[ChannelRef][]domain.Delivery{}
	for _, d := range reported {
		delete(unseen, d.ID)
		ref := ChannelRef{Campaign: d.CampaignID, Channel: d.Channel}
		before[ref] = append(before[ref], d)
	}
	applied.changes = make([]change, len(channels))
	var after []domain.Delivery
	for i := range channels {
		ch, c := &channels[i], &applied.changes[i]
		c.before = before[refOf(*ch)]
		c.effects = j.judge(*ch, c.before, results)
		c.effects.Ask(*ch, asked.batch, asked.isAnswered, j.now)
		if err := ch.Settle(c.before, c.effects.Rows); err != nil {
			return applied, err
		}
		after = append(after, c.effects.Rows...)
	}
	applied.missing = slices.Collect(maps.Keys(unseen))
	if err := tx.SaveDeliveries(ctx, after); err != nil {
		return applied, err
	}
	if err := readCounters(ctx, tx, channels); err != nil {
		return applied, err
	}
	pauses, err := endChannels(ctx, tx, channels, applied.changes, j.now)
	if err != nil {
		return applied, err
	}
	if applied.closed, err = noteAddresses(ctx, tx, applied.changes); err != nil {
		return applied, err
	}
	if err := completeChanged(ctx, tx, applied.changes, j.now); err != nil {
		return applied, err
	}
	applied.pauses, err = continueChains(ctx, tx, applied.changes, pauses)
	return applied, err
}

func (j judge) judge(ch domain.CampaignChannel, people []domain.Delivery, results []domain.Result) domain.ResultEffects {
	reports := make([]domain.Report, len(results))
	for i, r := range results {
		reason, isStop := j.codes.Explain(ch.State().Channel, r.Code)
		reports[i] = domain.Report{Result: r, Reason: reason, IsStop: isStop}
	}
	return domain.ApplyResults(ch, people, reports, j.waits, j.now)
}

// endChannels ends what is finished, stops what everybody refused and saves all channels.
func endChannels(
	ctx context.Context, tx Tx, channels []domain.CampaignChannel, changes []change, now time.Time,
) (pauses map[domain.Channel]domain.Interruption, err error) {
	var suspects []domain.BatchID
	for i := range channels {
		if changes[i].isClosed = channels[i].CloseIfDone(now); channels[i].IsOpen() {
			suspects = append(suspects, changes[i].effects.FailedBatch...)
		}
	}
	batches := map[domain.BatchID][]domain.StatusCount{}
	if len(suspects) > 0 {
		if batches, err = tx.CountBatches(ctx, suspects); err != nil {
			return nil, err
		}
	}
	pauses = map[domain.Channel]domain.Interruption{}
	for i := range channels {
		ch, c := &channels[i], &changes[i]
		cancel, pause := judgeBatches(*ch, c.effects.FailedBatch, batches)
		if pause != nil {
			pauses[ch.State().Channel] = *pause
		}
		if c.isCancelled = cancel != nil && ch.IsSending(); c.isCancelled {
			ch.Cancel(*cancel)
			c.isClosed = ch.CloseIfDone(now)
		}
		c.channel = ch.State()
	}
	return pauses, tx.SaveChannels(ctx, channels...)
}

// judgeBatches looks for a batch that failed as a whole. Batches of an ended channel are not counted.
func judgeBatches(
	ch domain.CampaignChannel, failed []domain.BatchID, batches map[domain.BatchID][]domain.StatusCount,
) (cancel *domain.CancelReason, pause *domain.Interruption) {
	for _, batch := range failed {
		cancelled, paused := ch.JudgeBatch(batches[batch])
		if cancelled != nil {
			return cancelled, nil
		}
		if paused != nil {
			pause = paused
		}
	}
	return nil, pause
}

// noteAddresses opens addresses that work, closes those that failed for good (D45), and closes the
// consent of everybody who wants no more messages.
func noteAddresses(ctx context.Context, tx Tx, changes []change) (closed []domain.AddressBlock, err error) {
	var reached []AddressRef
	var faults []domain.AddressBlock
	var optOuts []domain.Consent
	for _, c := range changes {
		for _, customer := range c.effects.Reached {
			reached = append(reached, AddressRef{Customer: customer, Channel: c.channel.Channel})
		}
		faults = append(faults, c.effects.Faults...)
		optOuts = append(optOuts, c.effects.OptOuts...)
	}
	if len(reached) > 0 {
		if err := tx.OpenAddresses(ctx, reached); err != nil {
			return nil, err
		}
	}
	if len(faults) > 0 {
		if closed, err = tx.NoteAddressFaults(ctx, faults); err != nil {
			return nil, err
		}
	}
	if len(optOuts) == 0 {
		return closed, nil
	}
	return closed, tx.WithdrawConsents(ctx, optOuts)
}

// completeChanged looks at the campaigns of the closed channels. The last of those channels reports the end.
func completeChanged(ctx context.Context, tx Tx, changes []change, now time.Time) error {
	last := map[domain.CampaignID]*change{}
	for i := range changes {
		if c := &changes[i]; c.isClosed {
			last[c.channel.CampaignID] = c
		}
	}
	completed, err := completeCampaigns(ctx, tx, slices.Collect(maps.Keys(last)), now)
	for _, id := range completed {
		last[id].isCampaignCompleted = true
	}
	return err
}

// continueChains pauses the channels, skips who waits in a cancelled one and wakes those with a new retry.
func continueChains(
	ctx context.Context, tx Tx, changes []change, why map[domain.Channel]domain.Interruption,
) (pauses []*pause, err error) {
	for _, channel := range slices.Sorted(maps.Keys(why)) {
		p, err := pauseChain(ctx, tx, channel, why[channel], "unrecognized_error")
		if err != nil {
			return nil, err
		}
		pauses = append(pauses, p)
	}
	retries := map[domain.Channel]bool{}
	var cancelled []ChannelRef
	for _, c := range changes {
		if c.effects.NeedsRetry {
			retries[c.channel.Channel] = true
		}
		if c.isCancelled {
			cancelled = append(cancelled, ChannelRef{Campaign: c.channel.CampaignID, Channel: c.channel.Channel})
		}
	}
	if len(cancelled) > 0 {
		if err := tx.SkipWaitingLater(ctx, cancelled...); err != nil {
			return nil, err
		}
	}
	for _, channel := range slices.Sorted(maps.Keys(retries)) {
		if _, err := tx.WakeChain(ctx, channel); err != nil {
			return nil, err
		}
	}
	return pauses, nil
}
