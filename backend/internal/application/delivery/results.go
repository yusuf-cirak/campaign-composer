package delivery

import (
	"context"
	"time"

	"go.uber.org/zap"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/retry"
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

func refOf(ch domain.CampaignChannel) ChannelRef {
	s := ch.State()
	return ChannelRef{Campaign: s.CampaignID, Channel: s.Channel}
}

// AddressRef names the address of a person without showing it.
type AddressRef struct {
	Customer domain.CustomerID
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

// judge draws the jitter once for everything judged together: people who fail together come back
// together, in one request instead of many small ones.
func (r *Results) judge(now time.Time) judge {
	waits := make([]time.Duration, len(r.waits))
	for i, wait := range r.waits {
		waits[i] = retry.WithJitter(wait)
	}
	return judge{codes: r.codes, waits: waits, now: now}
}
