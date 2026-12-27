package postgres

import (
	"context"
	"fmt"
	"time"

	"smart-campaign-composer/internal/application/delivery"
	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/infrastructure/river"
)

// TakeSlot implements delivery.SendStore. All workers share the row, so their number changes nothing.
func (db *DB) TakeSlot(ctx context.Context, channel domain.Channel) (time.Duration, error) {
	var wait time.Duration
	err := db.pool.QueryRow(ctx, `UPDATE channel_state
		SET next_send_at = greatest(next_send_at, clock_timestamp()) + interval '1.05 seconds', turn_no = turn_no + 1
		WHERE channel = $1 RETURNING next_send_at - interval '1.05 seconds' - clock_timestamp()`, channel).Scan(&wait)
	if err != nil {
		return 0, fmt.Errorf("taking a slot: %w", err)
	}
	return wait, nil
}

// LockSendChain implements delivery.Tx. The outer query runs after the lock, and so does its clock.
func (tx *transaction) LockSendChain(
	ctx context.Context, channel domain.Channel,
) (chain domain.SendChain, now time.Time, err error) {
	if err := tx.enter(atSendChain); err != nil {
		return chain, now, err
	}
	s := domain.SendChainState{Channel: channel}
	err = tx.QueryRow(ctx, `SELECT pause_reason, paused_until, consecutive_failures, clock_timestamp()
		FROM (SELECT * FROM channel_state WHERE channel = $1 FOR NO KEY UPDATE) locked`, channel).
		Scan(&s.PauseReason, &s.PausedUntil, &s.Failures, &now)
	if err != nil {
		return chain, now, fmt.Errorf("locking send chain: %w", err)
	}
	return domain.RestoreSendChain(s), now, nil
}

// SaveSendChain implements delivery.Tx.
func (tx *transaction) SaveSendChain(ctx context.Context, chain domain.SendChain) error {
	if err := tx.enter(atSendChain); err != nil {
		return err
	}
	s := chain.State()
	if _, err := tx.Exec(ctx, `UPDATE channel_state SET pause_reason = $2, paused_until = $3, consecutive_failures = $4
		WHERE channel = $1`, s.Channel, s.PauseReason, s.PausedUntil, s.Failures); err != nil {
		return fmt.Errorf("saving send chain: %w", err)
	}
	return nil
}

// ResetFailures implements delivery.Tx.
func (tx *transaction) ResetFailures(ctx context.Context, channel domain.Channel) error {
	if err := tx.enter(atSendChain); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE channel_state SET consecutive_failures = 0
		WHERE channel = $1 AND consecutive_failures > 0`, channel); err != nil {
		return fmt.Errorf("resetting failures: %w", err)
	}
	return nil
}

// SkipWaitingLater implements delivery.Tx.
func (tx *transaction) SkipWaitingLater(ctx context.Context, channels ...delivery.ChannelRef) error {
	if err := tx.enter(atJobs); err != nil {
		return err
	}
	return tx.jobs.InsertMany(ctx, tx, column(channels, func(c delivery.ChannelRef) river.CancelArgs {
		return river.CancelArgs{CampaignID: c.Campaign, Channel: c.Channel}
	}))
}

// ContinueChain implements delivery.Tx. The job must be complete before the look at who waits: somebody
// added in between either is seen here or finds the way free for a job of their own.
func (tx *transaction) ContinueChain(ctx context.Context, job delivery.Job, channel domain.Channel) error {
	if err := tx.enter(atJobs); err != nil {
		return err
	}
	isOurs, err := river.Current{ID: job.ID, Attempt: job.Attempt}.Complete(ctx, tx)
	if err != nil || !isOurs {
		return err
	}
	at, isAny, err := nextWork(ctx, tx, channel)
	if err != nil || !isAny {
		return err
	}
	return tx.jobs.Follow(ctx, tx, river.SendArgs{Channel: channel}, at)
}

// nextWork reads who waits and lets the chain decide. The time is zero for work that is due: a database
// clock slightly ahead of ours would send the job through River's slow scheduler.
// OFFSET 0 keeps Postgres from running the check for first messages twice.
func nextWork(ctx context.Context, tx *transaction, channel domain.Channel) (at time.Time, isAny bool, err error) {
	s := domain.SendChainState{Channel: channel}
	var w domain.ChainWork
	err = tx.QueryRow(ctx, `SELECT s.paused_until, statement_timestamp(), work.has_first, work.next_retry,
			(SELECT d.next_check_at FROM deliveries d WHERE d.channel = s.channel AND d.status = 'unknown'
				ORDER BY d.next_check_at LIMIT 1),
			EXISTS (SELECT 1 FROM deliveries d WHERE d.channel = s.channel AND d.status = 'sending')
		FROM channel_state s CROSS JOIN LATERAL (
			SELECT coalesce(bool_or(f.has_first), false) AS has_first,
				min(CASE WHEN NOT f.has_first THEN (SELECT d.next_attempt_at FROM deliveries d WHERE d.channel = c.channel
					AND d.campaign_id = c.campaign_id AND d.status = 'pending' AND d.next_attempt_at IS NOT NULL
					ORDER BY d.next_attempt_at LIMIT 1) END) AS next_retry
			FROM campaign_channels c CROSS JOIN LATERAL (SELECT EXISTS (SELECT 1 FROM deliveries d
				WHERE d.channel = c.channel AND d.campaign_id = c.campaign_id
					AND d.status = 'pending' AND d.next_attempt_at IS NULL) AS has_first OFFSET 0) f
			WHERE c.channel = s.channel AND c.status = 'sending') work
		WHERE s.channel = $1`, channel).
		Scan(&s.PausedUntil, &w.Now, &w.HasFirst, &w.NextRetry, &w.NextCheck, &w.HasStranded)
	if err != nil {
		return at, false, fmt.Errorf("looking for waiting people: %w", err)
	}
	at, isAny = domain.RestoreSendChain(s).Next(w)
	if !at.After(w.Now) {
		at = time.Time{}
	}
	return at, isAny, nil
}

// WakeChannel implements delivery.SendStore.
func (db *DB) WakeChannel(ctx context.Context, channel domain.Channel) (isWoken bool, err error) {
	err = db.inTx(ctx, func(tx *transaction) error {
		isWoken, err = tx.WakeChain(ctx, channel)
		return err
	})
	return isWoken, err
}

// StartChain implements delivery.Tx.
func (tx *transaction) StartChain(ctx context.Context, channel domain.Channel) error {
	if err := tx.enter(atJobs); err != nil {
		return err
	}
	_, err := tx.jobs.Wake(ctx, tx, river.SendArgs{Channel: channel})
	return err
}

// WakeChain implements delivery.Tx.
func (tx *transaction) WakeChain(ctx context.Context, channel domain.Channel) (isWoken bool, err error) {
	if err := tx.enter(atJobs); err != nil {
		return false, err
	}
	at, isAny, err := nextWork(ctx, tx, channel)
	if err != nil || !isAny {
		return false, err
	}
	args := river.SendArgs{Channel: channel}
	if !at.IsZero() {
		return false, tx.jobs.InsertAt(ctx, tx, args, at)
	}
	return tx.jobs.Wake(ctx, tx, args)
}
