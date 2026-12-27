package delivery

import (
	"context"
	"errors"
	"time"

	"go.uber.org/zap"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/obs"
)

type ResultStore interface {
	Transactor
	// WakeResults starts the job again if events wait without one.
	WakeResults(ctx context.Context) error
	// DueBatches lists batches with a message that waits for its result too long.
	DueBatches(ctx context.Context, channel domain.Channel, limit int) ([]domain.BatchID, error)
	// UnclearBatches lists batches whose messages were maybe sent and whose next question is due.
	UnclearBatches(ctx context.Context, channel domain.Channel, limit int) ([]domain.BatchID, error)
	// OverdueChannels lists where people still wait although the launch was before the time.
	OverdueChannels(ctx context.Context, launchedBefore time.Time) ([]ChannelRef, error)
}

// ChannelRef names one channel of a campaign.
type ChannelRef struct {
	Campaign domain.CampaignID
	Channel  domain.Channel
}

type Lookup interface {
	// Lookup returns everybody of the batch whom the provider knows. A partial answer is an error.
	Lookup(ctx context.Context, channel domain.Channel, batch domain.BatchID) ([]domain.Result, error)
}

// Codes gives the provider's error codes a meaning.
type Codes interface {
	// Explain returns UnrecognizedError for a code nobody knows. isStop: the person wants no more messages.
	Explain(channel domain.Channel, code string) (reason domain.FailReason, isStop bool)
}

// Results turns the provider's reports into final states.
type Results struct {
	store  ResultStore
	lookup Lookup
	codes  Codes
	waits  []time.Duration
	log    *zap.Logger
}

func NewResults(
	store ResultStore, lookup Lookup, codes Codes, retryWaits []time.Duration, log *zap.Logger,
) *Results {
	return &Results{store: store, lookup: lookup, codes: codes, waits: retryWaits, log: log}
}

func (r *Results) Wake(ctx context.Context) error { return r.store.WakeResults(ctx) }

// Process works until no stored event is left.
func (r *Results) Process(ctx context.Context) (err error) {
	ctx, span := obs.Start(ctx, "webhook.process")
	defer func() { obs.End(span, err) }()
	const step = 1000
	for {
		if taken, err := r.ProcessSome(ctx, step); err != nil || taken < step {
			return err
		}
	}
}

// ProcessSome applies at most limit stored events in one transaction.
func (r *Results) ProcessSome(ctx context.Context, limit int) (taken int, err error) {
	j := r.judge(time.Now())
	var applied appliedResults
	err = r.store.Transact(ctx, func(tx Tx) (err error) {
		taken, applied, err = processEvents(ctx, tx, limit, j)
		return err
	})
	if err != nil {
		return 0, err
	}
	applied.report(ctx, r.log, "webhook")
	return taken, nil
}

func (r *Results) judge(now time.Time) judge { return judge{codes: r.codes, waits: r.waits, now: now} }

// Check asks the provider about messages whose result is late, and ends what waited too long.
func (r *Results) Check(ctx context.Context) error {
	expired, err := r.expire(ctx)
	if expired > 0 {
		r.log.Warn("people were not reached within a day", obs.Ctx(ctx), zap.Int("people", expired))
		obs.Count(ctx, obs.Expired, expired)
	}
	for _, channel := range domain.Channels {
		err = errors.Join(err, r.checkChannel(ctx, channel))
	}
	return err
}

// expire fails the people who waited too long.
func (r *Results) expire(ctx context.Context) (total int, err error) {
	channels, err := r.store.OverdueChannels(ctx, time.Now().Add(-domain.ExpireAfter))
	if err != nil {
		return 0, err
	}
	for _, c := range channels {
		n, err := endWaiting(ctx, r.store, r.log, c.Campaign, c.Channel, func(d domain.Delivery) domain.Delivery {
			return d.Failed(domain.Expired)
		})
		if total += n; err != nil {
			return total, err
		}
	}
	return total, nil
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
	j, asked := r.judge(time.Now()), question{batch: batch, isAnswered: askErr == nil}
	var applied appliedResults
	if err := r.store.Transact(ctx, func(tx Tx) (err error) {
		applied, err = applyResults(ctx, tx, asked, results, j)
		return err
	}); err != nil {
		return err
	}
	applied.report(ctx, r.log, "check")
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
