package delivery

import (
	"context"
	"errors"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.uber.org/zap"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/obs"
)

// DecideResults judges the results of one campaign channel while its rows are locked.
type DecideResults func(domain.CampaignChannel, []domain.Delivery, []domain.Result) domain.ResultEffects

type ResultStore interface {
	// WakeResults starts the job again if events wait without one.
	WakeResults(ctx context.Context) error
	// ProcessEvents applies at most limit stored events in one transaction.
	ProcessEvents(ctx context.Context, limit int, decide DecideResults) (taken int, missing []domain.DeliveryID, err error)
	// DueBatches lists batches with a message that waits for its result too long.
	DueBatches(ctx context.Context, channel domain.Channel, limit int) ([]domain.BatchID, error)
	// UnclearBatches lists batches whose messages were maybe sent and whose next question is due.
	UnclearBatches(ctx context.Context, channel domain.Channel, limit int) ([]domain.BatchID, error)
	// SaveAnswer applies what the provider said about a batch. decide gets all rows of the batch.
	SaveAnswer(ctx context.Context, batch domain.BatchID, results []domain.Result, decide DecideResults) error
	// Expire fails the people still waiting in campaigns launched before the time.
	Expire(ctx context.Context, launchedBefore time.Time) (int, error)
}

type Lookup interface {
	// Lookup returns everybody of the batch whom the provider knows. A partial answer is an error.
	Lookup(ctx context.Context, channel domain.Channel, batch domain.BatchID) ([]domain.Result, error)
}

// Results turns the provider's reports into final states.
type Results struct {
	store  ResultStore
	lookup Lookup
	waits  []time.Duration
	log    *zap.Logger
}

func NewResults(store ResultStore, lookup Lookup, retryWaits []time.Duration, log *zap.Logger) *Results {
	return &Results{store: store, lookup: lookup, waits: retryWaits, log: log}
}

func (r *Results) Wake(ctx context.Context) error { return r.store.WakeResults(ctx) }

// Process works until no stored event is left.
func (r *Results) Process(ctx context.Context) (err error) {
	ctx, span := obs.Start(ctx, "webhook.process")
	defer func() { obs.End(span, err) }()
	const step = 1000
	for {
		var changes []change
		taken, missing, err := r.store.ProcessEvents(ctx, step, r.decide(&changes, time.Now()))
		if err != nil {
			return err
		}
		if len(missing) > 0 {
			r.log.Warn("webhook events name unknown deliveries", obs.Ctx(ctx),
				zap.Int("events", len(missing)), zap.Stringer("first", missing[0]))
			obs.Count(ctx, obs.WebhookEvents, len(missing), "kind", "unknown_delivery")
		}
		r.report(ctx, "webhook", changes)
		if taken < step {
			return nil
		}
	}
}

// Check asks the provider about messages whose result is late, and ends what waited too long.
func (r *Results) Check(ctx context.Context) error {
	expired, err := r.store.Expire(ctx, time.Now().Add(-domain.ExpireAfter))
	if expired > 0 {
		r.log.Warn("people were not reached within a day", obs.Ctx(ctx), zap.Int("people", expired))
		obs.Count(ctx, obs.Expired, expired)
	}
	for _, channel := range domain.Channels {
		err = errors.Join(err, r.checkChannel(ctx, channel))
	}
	return err
}

// checkChannel asks about one batch after the other. shortcut: a provider that lets every question time
// out gets three a minute, ask in parallel if a thousand batches ever wait at once.
func (r *Results) checkChannel(ctx context.Context, channel domain.Channel) error {
	const step, longest = 100, 25 * time.Second
	for end := time.Now().Add(longest); time.Now().Before(end); {
		batches, err := r.store.DueBatches(ctx, channel, step)
		if err != nil || len(batches) == 0 {
			return err
		}
		for _, batch := range batches {
			if time.Now().After(end) {
				return nil
			}
			if err := r.checkBatch(ctx, channel, batch); err != nil {
				return err
			}
		}
	}
	return nil
}

// AskUnclear asks about messages that were maybe sent. It takes a part of a send job's time only; the
// next job of the chain goes on with the rest.
func (r *Results) AskUnclear(ctx context.Context, channel domain.Channel) error {
	const most, longest = 100, 10 * time.Second
	batches, err := r.store.UnclearBatches(ctx, channel, most)
	if err != nil {
		return err
	}
	for end := time.Now().Add(longest); len(batches) > 0 && time.Now().Before(end); batches = batches[1:] {
		if err := r.checkBatch(ctx, channel, batches[0]); err != nil {
			return err
		}
	}
	return nil
}

func (r *Results) checkBatch(ctx context.Context, channel domain.Channel, batch domain.BatchID) (err error) {
	ctx, span := obs.StartRoot(ctx, "delivery.check", [16]byte{}, obs.Channel(channel), obs.Batch(batch))
	defer func() { obs.End(span, err) }()
	obs.LinkToTrace(ctx, batch)
	results, askErr := r.ask(ctx, channel, batch)
	now := time.Now()
	var changes []change
	apply := r.decide(&changes, now)
	err = r.store.SaveAnswer(ctx, batch, results,
		func(ch domain.CampaignChannel, rows []domain.Delivery, results []domain.Result) domain.ResultEffects {
			before := len(changes)
			e := apply(ch, rows, results)
			for i, d := range e.Rows {
				if d.BatchID != nil && *d.BatchID == batch {
					e.Rows[i] = d.Asked(ch, askErr == nil, now)
				}
				e.NeedsRetry = e.NeedsRetry || d.Status == domain.Unknown && e.Rows[i].Status == domain.Pending
			}
			changes[before].effects = e
			return e
		})
	if err != nil {
		return err
	}
	r.report(ctx, "check", changes)
	return nil
}

func (r *Results) ask(ctx context.Context, channel domain.Channel, batch domain.BatchID) (results []domain.Result, err error) {
	ctx, span := obs.Start(ctx, "provider.lookup")
	defer func() { obs.End(span, err) }()
	began := time.Now()
	results, err = r.lookup.Lookup(ctx, channel, batch)
	outcome := "answered"
	if err != nil {
		outcome = "failed"
		r.log.Warn("the provider did not answer a question", obs.Ctx(ctx), zap.Error(err))
	}
	obs.ProviderDuration.Record(ctx, time.Since(began).Seconds(),
		obs.Labels("operation", "lookup", "channel", string(channel), "outcome", outcome))
	obs.Count(ctx, obs.ProviderLookups, 1, "channel", string(channel), "outcome", outcome)
	return results, err
}

// change is what a transaction did to one campaign channel, kept until it has committed.
type change struct {
	state   domain.CampaignChannelState
	before  []domain.Delivery
	effects domain.ResultEffects
}

func (r *Results) decide(changes *[]change, now time.Time) DecideResults {
	return func(ch domain.CampaignChannel, rows []domain.Delivery, results []domain.Result) domain.ResultEffects {
		e := domain.ApplyResults(ch, rows, results, r.waits, now)
		*changes = append(*changes, change{state: ch.State(), before: rows, effects: e})
		return e
	}
}

// report leaves one span and one log line per batch, linked to the trace of its sending.
func (r *Results) report(ctx context.Context, source string, changes []change) {
	for _, c := range changes {
		channel := string(c.state.Channel)
		ctx := obs.Tag(ctx, obs.Campaign(c.state.CampaignID), obs.Channel(channel))
		for _, unknown := range c.effects.Unknown {
			r.log.Warn("unrecognized provider code", obs.Ctx(ctx), zap.String("code", unknown.Code))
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
			r.reportBatch(ctx, source, batch, counts)
		}
	}
}

func (r *Results) reportBatch(ctx context.Context, source string, batch domain.BatchID, counts map[domain.DeliveryStatus]int) {
	ctx, span := obs.Start(ctx, "delivery.results", obs.Batch(batch), attribute.String("source", source))
	defer span.End()
	obs.LinkToTrace(ctx, batch)
	fields := []zap.Field{obs.Ctx(ctx)}
	for status, n := range counts {
		span.SetAttributes(attribute.Int(string(status), n))
		fields = append(fields, zap.Int(string(status), n))
	}
	r.log.Info("results applied", fields...)
}
