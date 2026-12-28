package delivery

import (
	"context"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/obs"
)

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
	const shown = 100 * time.Millisecond
	fields := []zap.Field{
		zap.String("reason", string(p.reason)), zap.String("cause", p.cause), zap.Int("failures", p.failures),
		zap.String("wait", p.wait.Round(shown).String()), zap.String("jitter", p.jitter.Round(shown).String()),
	}
	log.Warn("channel paused", append(fields, obs.Ctx(obs.Tag(ctx, obs.Channel(p.channel))))...)
	for _, id := range p.campaigns {
		obs.Event(obs.Tag(ctx, obs.Campaign(id), obs.Channel(p.channel)), log, "channel_paused", fields...)
	}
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
	retries := map[domain.BatchID]domain.Delivery{} // one of the people who wait for the same retry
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
			retries[*old.BatchID] = now
		}
		obs.Count(ctx, obs.Results, 1, "channel", channel, "source", source, "status", string(now.Status), "reason", now.Reason)
	}
	for batch, counts := range perBatch {
		reportBatch(ctx, log, source, batch, counts, retries[batch])
	}
}

func reportBatch(
	ctx context.Context, log *zap.Logger, source string, batch domain.BatchID, counts map[domain.DeliveryStatus]int,
	retried domain.Delivery,
) {
	ctx, span := obs.Start(ctx, "delivery.results", obs.Batch(batch), attribute.String("source", source))
	defer span.End()
	obs.LinkToTrace(ctx, batch)
	fields := []zap.Field{obs.Ctx(ctx)}
	for status, n := range counts {
		span.SetAttributes(attribute.Int(string(status), n))
		fields = append(fields, zap.Int(string(status), n))
	}
	if at := retried.NextAttemptAt; at != nil {
		const shown = 100 * time.Millisecond
		wait, attempt := max(0, time.Until(*at)).Round(shown).String(), retried.Attempts+retried.AmbiguousAttempts+1
		span.SetAttributes(attribute.String("retry_in", wait), attribute.Int("next_attempt", attempt))
		fields = append(fields, zap.String("retry_in", wait), zap.Int("next_attempt", attempt))
	}
	log.Info("results applied", fields...)
}

// turnCounts holds the numbers of a batch that its saved rows do not show.
type turnCounts struct {
	checked int // people looked at
	sent    int // people in the request
	early   int // accepted people whose result was stored before the turn, so the turn left their rows alone
}

// report describes a batch in its span, in one log line and in the counters. rows is empty when the
// result could not be saved.
func (s *Sender) report(
	ctx context.Context, channel domain.Channel, o domain.Outcome, took time.Duration, n turnCounts, rows []domain.Delivery,
) {
	counts := map[domain.DeliveryStatus]int{}
	for _, d := range rows {
		counts[d.Status]++
		obs.Count(ctx, obs.Turns, 1, "channel", string(channel), "status", string(d.Status), "reason", d.Reason)
	}
	if n.early > 0 {
		counts[domain.ProviderSent] += n.early
		obs.Count(ctx, obs.Turns, n.early, "channel", string(channel), "status", string(domain.ProviderSent), "reason", "")
	}
	obs.Count(ctx, obs.Retries, counts[domain.Pending], "channel", string(channel), "cause", string(o.Kind))
	fields := []zap.Field{obs.Ctx(ctx), zap.String("outcome", string(o.Kind)),
		zap.String("operation_id", o.OperationID), zap.Duration("took", took)}
	span := trace.SpanFromContext(ctx)
	span.SetAttributes(attribute.String("outcome", string(o.Kind)), attribute.Int64("provider_ms", took.Milliseconds()))
	for _, c := range []struct {
		name string
		n    int
	}{
		{"selected", n.checked}, {"skipped", n.checked - n.sent + counts[domain.Skipped]},
		{"accepted", counts[domain.ProviderSent]}, {"refused", counts[domain.Failed]},
		{"returned", counts[domain.Pending]}, {"unclear", counts[domain.Unknown]},
	} {
		fields = append(fields, zap.Int(c.name, c.n))
		span.SetAttributes(attribute.Int(c.name, c.n))
	}
	s.log.Info("batch finished", fields...)
}
