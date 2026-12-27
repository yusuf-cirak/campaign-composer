package delivery

import (
	"context"
	"time"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/obs"
)

// claimed is a batch after the last check.
type claimed struct {
	settled

	checked []domain.Delivery  // everybody who was looked at
	leaving []domain.Recipient // those who passed
}

// claimBatch makes the last check and reserves the people who pass it.
func (s *Sender) claimBatch(ctx context.Context, turn Turn, batch domain.BatchID) (m Message, checked int, err error) {
	m, isReady, err := newMessage(turn.Campaign, turn.Channel, s.buttonURL)
	if err != nil {
		return m, 0, err
	}
	m.Batch = batch
	var c claimed
	if err := s.store.Transact(ctx, func(tx Tx) (err error) {
		c, err = claim(ctx, tx, turn, batch, isReady, time.Now())
		return err
	}); err != nil {
		return m, 0, err
	}
	c.report(ctx, s.log)
	for _, d := range c.checked {
		if d.Status == domain.Skipped {
			obs.Count(ctx, obs.Turns, 1, "channel", string(turn.Channel), "status", string(d.Status), "reason", d.Reason)
		}
	}
	for _, person := range c.leaving {
		m.add(person)
	}
	return m, len(c.checked), nil
}

// claim does nothing on a channel that no longer sends.
func claim(
	ctx context.Context, tx Tx, turn Turn, batch domain.BatchID, isTextReady bool, now time.Time,
) (c claimed, err error) {
	ch, err := tx.LockChannel(ctx, turn.Campaign.ID, turn.Channel)
	if err != nil || !ch.IsSending() {
		return c, err
	}
	if err := tx.NoteTurn(ctx, turn.Campaign.ID, turn.Channel); err != nil {
		return c, err
	}
	waiting, err := tx.LockWaiting(ctx, turn.People)
	if err != nil {
		return c, err
	}
	people, err := tx.Recipients(ctx, turn, waiting)
	if err != nil {
		return c, err
	}
	c.checked = domain.CheckRecipients(people, batch, turn.Campaign.IncludeBlocked, isTextReady)
	for i, d := range c.checked {
		if d.Status == domain.Sending {
			c.leaving = append(c.leaving, people[i])
		}
	}
	c.settled, err = settle(ctx, tx, ch, waiting, c.checked, now)
	return c, err
}
