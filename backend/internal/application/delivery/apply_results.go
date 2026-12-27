package delivery

import (
	"context"
	"maps"
	"slices"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.uber.org/zap"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/obs"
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
	applied.changes = make([]change, len(channels))
	var after []domain.Delivery
	for i := range channels {
		ch, c := &channels[i], &applied.changes[i]
		if c.before, err = tx.LockReported(ctx, *ch, asked.batch, people); err != nil {
			return applied, err
		}
		for _, d := range c.before {
			delete(unseen, d.ID)
		}
		c.effects = j.judge(*ch, c.before, results)
		c.effects.Ask(*ch, asked.batch, asked.isAnswered, j.now)
		if err := count(ctx, tx, ch, c.before, c.effects.Rows); err != nil {
			return applied, err
		}
		after = append(after, c.effects.Rows...)
	}
	applied.missing = slices.Collect(maps.Keys(unseen))
	if err := tx.SaveDeliveries(ctx, after); err != nil {
		return applied, err
	}
	pauses, err := endChannels(ctx, tx, channels, applied.changes, j.now)
	if err != nil {
		return applied, err
	}
	if applied.closed, err = noteAddresses(ctx, tx, applied.changes); err != nil {
		return applied, err
	}
	if err := completeCampaigns(ctx, tx, applied.changes, j.now); err != nil {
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
		if err := tx.SaveChannel(ctx, *ch); err != nil {
			return nil, err
		}
	}
	return pauses, nil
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
	var optOuts []domain.Consent
	for _, c := range changes {
		if len(c.effects.Reached) > 0 {
			if err := tx.OpenAddresses(ctx, c.channel.Channel, c.effects.Reached); err != nil {
				return nil, err
			}
		}
		for _, fault := range slices.SortedFunc(slices.Values(c.effects.Faults), func(a, b domain.AddressBlock) int {
			return int(a.CustomerID - b.CustomerID)
		}) {
			block, err := tx.NoteAddressFault(ctx, fault)
			if err != nil {
				return nil, err
			}
			if block.IsClosed() {
				closed = append(closed, block)
			}
		}
		optOuts = append(optOuts, c.effects.OptOuts...)
	}
	if len(optOuts) == 0 {
		return closed, nil
	}
	return closed, tx.WithdrawConsents(ctx, optOuts)
}

// completeCampaigns looks at every campaign once, after the last of its channels that ended.
func completeCampaigns(ctx context.Context, tx Tx, changes []change, now time.Time) (err error) {
	for i := range changes {
		c := &changes[i]
		if !c.isClosed || slices.ContainsFunc(changes[i+1:], func(later change) bool {
			return later.isClosed && later.channel.CampaignID == c.channel.CampaignID
		}) {
			continue
		}
		if c.isCampaignCompleted, err = completeCampaign(ctx, tx, c.channel.CampaignID, now); err != nil {
			return err
		}
	}
	return nil
}

// continueChains pauses the channels, skips who waits in a cancelled one and wakes those with a new retry.
func continueChains(
	ctx context.Context, tx Tx, changes []change, why map[domain.Channel]domain.Interruption,
) (pauses []*pause, err error) {
	for _, channel := range slices.Sorted(maps.Keys(why)) {
		p, err := pauseChain(ctx, tx, channel, why[channel])
		if err != nil {
			return nil, err
		}
		pauses = append(pauses, p)
	}
	retries := map[domain.Channel]bool{}
	for _, c := range changes {
		if c.effects.NeedsRetry {
			retries[c.channel.Channel] = true
		}
		if !c.isCancelled {
			continue
		}
		if err := tx.SkipWaitingLater(ctx, c.channel.CampaignID, c.channel.Channel); err != nil {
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

// report leaves the story of the campaigns, and one span and one log line per batch.
func (a appliedResults) report(ctx context.Context, log *zap.Logger, source string) {
	for _, block := range a.closed {
		obs.Count(ctx, obs.ClosedAddresses, 1, "channel", string(block.Channel), "reason", string(block.Reason))
	}
	for _, c := range a.changes {
		c.report(ctx, log)
	}
	for _, p := range a.pauses {
		p.report(ctx, log)
	}
	if len(a.missing) > 0 {
		log.Warn("webhook events name unknown deliveries", obs.Ctx(ctx),
			zap.Int("events", len(a.missing)), zap.Stringer("first", a.missing[0]))
		obs.Count(ctx, obs.WebhookEvents, len(a.missing), "kind", "unknown_delivery")
	}
	for _, c := range a.changes {
		c.reportBatches(ctx, log, source)
	}
}

// reportBatches leaves one span and one log line per batch, linked to the trace of its sending.
func (c change) reportBatches(ctx context.Context, log *zap.Logger, source string) {
	channel := string(c.channel.Channel)
	ctx = obs.Tag(ctx, obs.Campaign(c.channel.CampaignID), obs.Channel(channel))
	for _, unknown := range c.effects.Unknown {
		log.Warn("unrecognized provider code", obs.Ctx(ctx), zap.String("code", unknown.Code))
	}
	perBatch := map[domain.BatchID]map[domain.DeliveryStatus]int{}
	for i, old := range c.before {
		now := c.effects.Rows[i]
		if now.Status == domain.Pending && now.AmbiguousAttempts > old.AmbiguousAttempts {
			obs.Count(ctx, obs.PossibleDuplicates, 1, "channel", channel)
		}
		if now.Status == old.Status || old.BatchID == nil {
			continue
		}
		if perBatch[*old.BatchID] == nil {
			perBatch[*old.BatchID] = map[domain.DeliveryStatus]int{}
		}
		perBatch[*old.BatchID][now.Status]++
		if now.Status == domain.Pending {
			obs.Count(ctx, obs.Retries, 1, "channel", channel, "cause", source)
		}
		obs.Count(ctx, obs.Results, 1, "channel", channel, "source", source, "status", string(now.Status), "reason", now.Reason)
	}
	for batch, counts := range perBatch {
		reportBatch(ctx, log, source, batch, counts)
	}
}

func reportBatch(
	ctx context.Context, log *zap.Logger, source string, batch domain.BatchID, counts map[domain.DeliveryStatus]int,
) {
	ctx, span := obs.Start(ctx, "delivery.results", obs.Batch(batch), attribute.String("source", source))
	defer span.End()
	obs.LinkToTrace(ctx, batch)
	fields := []zap.Field{obs.Ctx(ctx)}
	for status, n := range counts {
		span.SetAttributes(attribute.Int(string(status), n))
		fields = append(fields, zap.Int(string(status), n))
	}
	log.Info("results applied", fields...)
}
