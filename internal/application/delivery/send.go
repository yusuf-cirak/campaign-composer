package delivery

import (
	"context"
	"sync"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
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
	// NextTurn returns nil when the channel is paused or nobody is due.
	NextTurn(ctx context.Context, channel domain.Channel) (*Turn, error)
	// TakeSlot reserves the channel's next free second for one request and returns the time until then.
	TakeSlot(ctx context.Context, channel domain.Channel) (time.Duration, error)
	// InterruptedBatches lists batches with people still on the way, SettleInterrupted ends that state.
	InterruptedBatches(ctx context.Context, channel domain.Channel) ([]domain.BatchID, error)
	SettleInterrupted(ctx context.Context, batch domain.BatchID,
		decide func(domain.CampaignChannel, []domain.Delivery) []domain.Delivery) error
	// ClaimBatch reads the people as they are now, lets check decide and saves the decision. On a
	// channel that no longer sends it does nothing.
	ClaimBatch(ctx context.Context, turn Turn, check func([]domain.Recipient) []domain.Delivery) error
	// SaveTurn applies decide to the people still on the way with this batch. In the same transaction
	// it completes the job and adds the next one.
	SaveTurn(ctx context.Context, job Job, turn Turn, batch domain.BatchID,
		decide func(domain.CampaignChannel, []domain.Delivery) domain.TurnResult) error
	// EndTurn completes a job that sent nothing and adds the next one if anybody waits.
	EndTurn(ctx context.Context, job Job, channel domain.Channel) error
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
		return s.store.EndTurn(ctx, job, channel)
	}
	batch := domain.NewBatchID()
	ctx, span := obs.StartRoot(ctx, "delivery.batch", batch,
		obs.Batch(batch), obs.Campaign(turn.Campaign.ID), obs.Channel(channel))
	defer func() { obs.End(span, err) }()

	latest, err := s.waitForSlot(ctx, channel)
	if err != nil {
		return err
	}
	message, checked, err := s.claim(ctx, *turn, batch)
	if err != nil {
		return err
	}
	if len(message.To) == 0 {
		s.log.Info("batch had nobody left", obs.Ctx(ctx), zap.Int("skipped", checked))
		span.SetAttributes(attribute.String("outcome", "nobody_left"), attribute.Int("selected", checked), attribute.Int("skipped", checked))
		return s.store.EndTurn(ctx, job, channel)
	}
	outcome, took := domain.Outcome{Kind: domain.NotSent}, time.Duration(0)
	if time.Now().Before(latest) {
		outcome, took = s.send(ctx, message)
	}
	rows, err := s.save(ctx, job, *turn, batch, outcome)
	s.report(ctx, turn.Channel, outcome, took, checked, rows)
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

// report describes a batch in its span, in one log line and in the counters. rows is empty when the
// result could not be saved.
func (s *Sender) report(
	ctx context.Context, channel domain.Channel, o domain.Outcome, took time.Duration, checked int, rows []domain.Delivery,
) {
	counts := map[domain.DeliveryStatus]int{}
	for _, d := range rows {
		counts[d.Status]++
		obs.Count(ctx, obs.Turns, 1, "channel", string(channel), "status", string(d.Status), "reason", d.Reason)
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
		{"selected", checked}, {"skipped", checked - len(rows) + counts[domain.Skipped]},
		{"accepted", counts[domain.ProviderSent]}, {"refused", counts[domain.Failed]},
		{"returned", counts[domain.Pending]}, {"unclear", counts[domain.Unknown]},
	} {
		fields = append(fields, zap.Int(c.name, c.n))
		span.SetAttributes(attribute.Int(c.name, c.n))
	}
	s.log.Info("batch finished", fields...)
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

// claim makes the last check and reserves the people who pass it.
func (s *Sender) claim(ctx context.Context, turn Turn, batch domain.BatchID) (m Message, checked int, err error) {
	m, isReady, err := newMessage(turn.Campaign, turn.Channel, s.buttonURL)
	if err != nil {
		return m, 0, err
	}
	m.Batch = batch
	var rows []domain.Delivery
	err = s.store.ClaimBatch(ctx, turn, func(people []domain.Recipient) []domain.Delivery {
		rows = domain.CheckRecipients(people, batch, turn.Campaign.IncludeBlocked, isReady)
		checked = len(rows)
		for i, row := range rows {
			if row.Status == domain.Sending {
				m.add(people[i])
			}
		}
		return rows
	})
	if err != nil {
		return m, 0, err
	}
	for _, d := range rows {
		if d.Status == domain.Skipped {
			obs.Count(ctx, obs.Turns, 1, "channel", string(turn.Channel), "status", string(d.Status), "reason", d.Reason)
		}
	}
	return m, checked, nil
}

// save tries hard: after an answer the database is the only thing between a person and "maybe sent".
func (s *Sender) save(ctx context.Context, job Job, turn Turn, batch domain.BatchID, o domain.Outcome) (rows []domain.Delivery, err error) {
	const tries, firstWait, longest = 5, 200 * time.Millisecond, 15 * time.Second
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), longest)
	defer cancel()
	now := time.Now()
	for try, wait := 1, firstWait; ; try, wait = try+1, wait*2 {
		err := s.store.SaveTurn(ctx, job, turn, batch,
			func(ch domain.CampaignChannel, before []domain.Delivery) domain.TurnResult {
				result := domain.CloseTurn(ch, before, o, now)
				rows = result.Rows
				return result
			})
		if err == nil {
			return rows, nil
		}
		if try == tries {
			return nil, err
		}
		s.log.Warn("saving a batch failed", obs.Ctx(ctx), zap.Int("try", try), zap.Error(err))
		select {
		case <-ctx.Done():
			return nil, err
		case <-time.After(wait):
		}
	}
}

// WakeChannels is the safety net for a chain that broke.
func (s *Sender) WakeChannels(ctx context.Context) error {
	for _, channel := range domain.Channels {
		isWoken, err := s.store.WakeChannel(ctx, channel)
		if err != nil {
			return err
		}
		if isWoken {
			s.log.Info("send chain started by the timer", obs.Ctx(ctx), zap.String("channel", string(channel)))
			obs.Count(ctx, obs.RestartedChains, 1, "channel", string(channel))
		}
	}
	return nil
}
