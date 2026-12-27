package delivery

import (
	"context"
	"time"

	"go.uber.org/zap"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/obs"
)

// Receipts remembers acceptances outside the database. Sending works without it.
type Receipts interface {
	Note(ctx context.Context, batch domain.BatchID, operationID string) error
	// Find proves an acceptance. A missing record means nothing.
	Find(ctx context.Context, batch domain.BatchID) (operationID string, isFound bool, err error)
}

// note keeps the acceptance in case the database write after it fails. Sending does not wait for it.
func (s *Sender) note(ctx context.Context, batch domain.BatchID, operationID string) {
	const longest = 100 * time.Millisecond
	s.notes.Go(func() {
		defer func() {
			if cause := recover(); cause != nil {
				s.log.Error("writing a receipt panicked", obs.Ctx(ctx), zap.Any("cause", cause), zap.Stack("stack"))
				obs.Count(ctx, obs.LostReceipts, 1)
			}
		}()
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), longest)
		defer cancel()
		if err := s.receipts.Note(ctx, batch, operationID); err != nil {
			s.log.Warn("receipt not written", obs.Ctx(ctx), zap.Error(err))
			obs.Count(ctx, obs.LostReceipts, 1)
		}
	})
}

// Wait returns once the last receipts are written. Call it when no job runs any more.
func (s *Sender) Wait() { s.notes.Wait() }

// recover finds out what became of messages without a known answer. Only one job sends on a channel, so
// people still on the way at its start belong to a run that ended halfway.
func (s *Sender) recover(ctx context.Context, channel domain.Channel) error {
	batches, err := s.store.InterruptedBatches(ctx, channel)
	if err != nil {
		return err
	}
	for _, batch := range batches {
		if err := s.settleInterrupted(ctx, batch); err != nil {
			return err
		}
	}
	return s.results.AskUnclear(ctx, channel)
}

func (s *Sender) settleInterrupted(ctx context.Context, batch domain.BatchID) error {
	const longest = time.Second
	finding, cancel := context.WithTimeout(ctx, longest)
	defer cancel()
	operationID, isFound, err := s.receipts.Find(finding, batch)
	if err != nil {
		s.log.Warn("receipt not readable", obs.Ctx(ctx), zap.Error(err))
	}
	outcome := domain.Outcome{Kind: domain.Unanswered}
	if isFound {
		outcome = domain.Outcome{Kind: domain.Accepted, OperationID: operationID}
	}
	var changes []settled
	if err := s.store.Transact(ctx, func(tx Tx) (err error) {
		changes, err = closeInterrupted(ctx, tx, batch, outcome, time.Now())
		return err
	}); err != nil {
		return err
	}
	for _, c := range changes {
		c.report(ctx, s.log)
	}
	s.log.Warn("batch of an interrupted run", obs.Ctx(ctx), zap.Stringer("batch_id", batch), zap.Bool("has_receipt", isFound))
	obs.Count(ctx, obs.InterruptedBatches, 1, "receipt", map[bool]string{true: "found", false: "missing"}[isFound])
	return nil
}

// closeInterrupted ends the sending state of a batch. A batch belongs to one campaign, which may be gone.
func closeInterrupted(
	ctx context.Context, tx Tx, batch domain.BatchID, o domain.Outcome, now time.Time,
) ([]settled, error) {
	channels, err := tx.LockChannels(ctx, batch, nil)
	if err != nil {
		return nil, err
	}
	var changes []settled
	for _, ch := range channels {
		people, err := tx.LockBatch(ctx, batch, domain.Sending)
		if err != nil {
			return nil, err
		}
		s, err := settle(ctx, tx, ch, people, domain.CloseTurn(ch, people, o, now).Rows, now)
		if err != nil {
			return nil, err
		}
		changes = append(changes, s)
	}
	return changes, nil
}
