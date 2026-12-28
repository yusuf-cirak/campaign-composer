// Package delivery sends launched campaigns and follows every message to its result.
package delivery

import (
	"context"
	"sync"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.uber.org/zap"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/obs"
)

// Job is the running job of a chain. Saving a turn completes it and adds the next one.
type Job struct {
	ID      int64
	Attempt int
}

// Turn is whom a channel serves next: up to 100 people of one campaign.
type Turn struct {
	Campaign domain.CampaignState
	Channel  domain.Channel
	People   []domain.DeliveryID
}

type SendStore interface {
	Transactor

	// NextTurn returns nil when the channel is paused or nobody is due.
	NextTurn(ctx context.Context, channel domain.Channel) (*Turn, error)
	// TakeSlot reserves the channel's next free second for one request and returns the time until then.
	TakeSlot(ctx context.Context, channel domain.Channel) (time.Duration, error)
	// InterruptedBatches lists batches with people still on the way.
	InterruptedBatches(ctx context.Context, channel domain.Channel) ([]domain.BatchID, error)
	// WakeChannel starts the chain if somebody waits and no job is on its way. It reports whether it did.
	WakeChannel(ctx context.Context, channel domain.Channel) (bool, error)
}

type Provider interface {
	// Send never repeats a request on its own.
	Send(ctx context.Context, m Message) domain.Outcome
}

// Sender runs the turns of the send chains.
type Sender struct {
	store     SendStore
	provider  Provider
	receipts  Receipts
	results   *Results
	buttonURL string
	log       *zap.Logger
	notes     sync.WaitGroup // receipts being written
}

func NewSender(
	store SendStore, provider Provider, receipts Receipts, results *Results, buttonURL string, log *zap.Logger,
) *Sender {
	return &Sender{store: store, provider: provider, receipts: receipts, results: results, buttonURL: buttonURL, log: log}
}

// slotTolerance is how late a request may leave. Later it could share a second with the next one.
const slotTolerance = 50 * time.Millisecond

// SendTurn sends one request of the channel at most.
func (s *Sender) SendTurn(ctx context.Context, job Job, channel domain.Channel) (err error) {
	if err := s.recover(ctx, channel); err != nil {
		return err
	}
	turn, err := s.store.NextTurn(ctx, channel)
	if err != nil {
		return err
	}
	if turn == nil {
		return s.endTurn(ctx, job, channel)
	}
	batch := domain.NewBatchID()
	ctx, span := obs.StartRoot(ctx, "delivery.batch", batch,
		obs.Batch(batch), obs.Campaign(turn.Campaign.ID), obs.Channel(channel))
	defer func() { obs.End(span, err) }()

	latest, err := s.waitForSlot(ctx, channel)
	if err != nil {
		return err
	}
	message, checked, err := s.claimBatch(ctx, *turn, batch)
	if err != nil {
		return err
	}
	if len(message.To) == 0 {
		s.log.Info("batch had nobody left", obs.Ctx(ctx), zap.Int("skipped", checked))
		span.SetAttributes(attribute.String("outcome", "nobody_left"), attribute.Int("selected", checked), attribute.Int("skipped", checked))
		return s.endTurn(ctx, job, channel)
	}
	outcome, took := domain.Outcome{Kind: domain.NotSent}, time.Duration(0)
	if time.Now().Before(latest) {
		outcome, took = s.send(ctx, message)
	}
	rows, err := s.SaveTurn(ctx, job, *turn, batch, outcome)
	early := 0
	if err == nil && outcome.Kind == domain.Accepted {
		early = len(message.To) - len(rows)
	}
	s.report(ctx, turn.Channel, outcome, took, turnCounts{checked: checked, sent: len(message.To), early: early}, rows)
	return err
}

func (s *Sender) send(ctx context.Context, m Message) (domain.Outcome, time.Duration) {
	ctx, span := obs.Start(ctx, "provider.send")
	defer span.End()
	began := time.Now()
	outcome := s.provider.Send(ctx, m)
	took := time.Since(began)
	if outcome.Kind == domain.Accepted {
		s.note(ctx, m.Batch, outcome.OperationID)
	} else {
		obs.Fail(span, string(outcome.Kind))
	}
	obs.ProviderDuration.Record(ctx, took.Seconds(),
		obs.Labels("operation", "send", "channel", string(m.Channel), "outcome", string(outcome.Kind)))
	return outcome, took
}

// waitForSlot returns the time after which the slot is lost. The database measured the wait somewhere
// between asking and hearing the answer, so the start counts from the later end and the loss from the
// earlier one.
func (s *Sender) waitForSlot(ctx context.Context, channel domain.Channel) (latest time.Time, err error) {
	asked := time.Now()
	wait, err := s.store.TakeSlot(ctx, channel)
	if err != nil {
		return time.Time{}, err
	}
	select {
	case <-ctx.Done():
		return time.Time{}, ctx.Err()
	case <-time.After(wait):
		return asked.Add(wait + slotTolerance), nil
	}
}
