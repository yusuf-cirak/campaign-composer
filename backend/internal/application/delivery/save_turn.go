package delivery

import (
	"context"
	"time"

	"go.uber.org/zap"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/obs"
	"smart-campaign-composer/internal/retry"
)

// savedTurn is what one transaction changed, reported after the commit.
type savedTurn struct {
	settled

	people []domain.Delivery
	pause  *pause
}

// SaveTurn tries hard: after an answer the database is the only thing between a person and "maybe sent".
func (s *Sender) SaveTurn(
	ctx context.Context, job Job, turn Turn, batch domain.BatchID, o domain.Outcome,
) ([]domain.Delivery, error) {
	const tries, firstWait, longest = 5, 200 * time.Millisecond, 15 * time.Second
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), longest)
	defer cancel()
	now := time.Now()
	for try := 1; ; try++ {
		var saved savedTurn
		err := s.store.Transact(ctx, func(tx Tx) (err error) {
			saved, err = closeTurn(ctx, tx, job, turn, batch, o, now)
			return err
		})
		if err == nil {
			saved.report(ctx, s.log)
			saved.pause.report(ctx, s.log)
			return saved.people, nil
		}
		if try == tries {
			return nil, err
		}
		s.log.Warn("saving a batch failed", obs.Ctx(ctx), zap.Int("try", try), zap.Error(err))
		select {
		case <-ctx.Done():
			return nil, err
		case <-time.After(retry.WithJitter(retry.Backoff(firstWait, longest, try))):
		}
	}
}

// closeTurn writes what the provider's answer means and continues the chain.
func closeTurn(
	ctx context.Context, tx Tx, job Job, turn Turn, batch domain.BatchID, o domain.Outcome, now time.Time,
) (saved savedTurn, err error) {
	ch, err := tx.LockChannel(ctx, turn.Campaign.ID, turn.Channel)
	if err != nil {
		return saved, err
	}
	// A run that froze may find its people settled, on their way with a newer batch, or called unclear by
	// its replacement. Its answer is still the truth about this batch.
	people, err := tx.LockBatch(ctx, batch, domain.Sending, domain.Unknown)
	if err != nil {
		return saved, err
	}

	result := domain.CloseTurn(ch, people, o, now)
	isCancelled := result.Cancel != nil && ch.IsSending()
	if isCancelled {
		ch.Cancel(*result.Cancel)
	}
	if saved.settled, err = settle(ctx, tx, ch, people, result.Rows, now); err != nil {
		return saved, err
	}
	saved.people, saved.isCancelled = result.Rows, isCancelled

	if result.IsHealthy {
		if err := tx.ResetFailures(ctx, turn.Channel); err != nil {
			return saved, err
		}
	}
	if result.Interruption != nil {
		if saved.pause, err = pauseChain(ctx, tx, turn.Channel, *result.Interruption, string(o.Kind)); err != nil {
			return saved, err
		}
	}
	if isCancelled {
		if err := tx.SkipWaitingLater(ctx, refOf(ch)); err != nil {
			return saved, err
		}
	}
	return saved, tx.ContinueChain(ctx, job, turn.Channel)
}

// endTurn completes a job that sent nothing and adds the next one if anybody waits.
func (s *Sender) endTurn(ctx context.Context, job Job, channel domain.Channel) error {
	return s.store.Transact(ctx, func(tx Tx) error { return tx.ContinueChain(ctx, job, channel) })
}
