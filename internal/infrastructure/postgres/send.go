package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"go.uber.org/zap"

	"smart-campaign-composer/internal/application/delivery"
	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/infrastructure/river"
	"smart-campaign-composer/internal/obs"
)

// Conditions on status are written out in this file because a partial index is not used for a parameter.

// NextTurn implements delivery.SendStore. Campaigns take turns, the one that waited longest first. A
// campaign with only retries left goes behind the others except in every tenth turn.
func (db *DB) NextTurn(ctx context.Context, channel domain.Channel) (*delivery.Turn, error) {
	var id domain.CampaignID
	err := db.pool.QueryRow(ctx, `SELECT c.campaign_id
		FROM channel_state s
		JOIN campaign_channels c ON c.channel = s.channel AND c.status = 'sending'
		CROSS JOIN LATERAL (SELECT
			EXISTS (SELECT 1 FROM deliveries d WHERE d.channel = c.channel AND d.campaign_id = c.campaign_id
				AND d.status = 'pending' AND d.next_attempt_at IS NULL) AS first,
			EXISTS (SELECT 1 FROM deliveries d WHERE d.channel = c.channel AND d.campaign_id = c.campaign_id
				AND d.status = 'pending' AND d.next_attempt_at <= statement_timestamp()) AS retry) has
		WHERE s.channel = $1 AND (s.paused_until IS NULL OR s.paused_until <= statement_timestamp())
			AND (has.first OR has.retry)
		ORDER BY (has.first OR s.turn_no % 10 = 0) DESC, c.last_served_at NULLS FIRST, c.campaign_id
		LIMIT 1`, channel).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil //nolint:nilnil // nobody to serve is a normal answer
	}
	if err != nil {
		return nil, fmt.Errorf("choosing campaign: %w", err)
	}
	c, err := db.Campaign(ctx, id)
	if err != nil {
		return nil, err
	}
	first, err := db.waiting(ctx, id, channel, "next_attempt_at IS NULL")
	if err != nil {
		return nil, err
	}
	retries, err := db.waiting(ctx, id, channel, "next_attempt_at <= statement_timestamp()")
	if err != nil {
		return nil, err
	}
	return &delivery.Turn{Campaign: c.State(), Channel: channel, People: domain.ShareTurn(first, retries)}, nil
}

func (db *DB) waiting(
	ctx context.Context, id domain.CampaignID, channel domain.Channel, condition string,
) ([]domain.DeliveryID, error) {
	rows, err := db.pool.Query(ctx, `SELECT id FROM deliveries WHERE channel = $1 AND campaign_id = $2
		AND status = 'pending' AND `+condition+` ORDER BY next_attempt_at LIMIT $3`, channel, id, domain.TurnSize)
	if err != nil {
		return nil, fmt.Errorf("choosing people: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[domain.DeliveryID])
	if err != nil {
		return nil, fmt.Errorf("choosing people: %w", err)
	}
	return ids, nil
}

// InterruptedBatches implements delivery.SendStore.
func (db *DB) InterruptedBatches(ctx context.Context, channel domain.Channel) ([]domain.BatchID, error) {
	return db.batches(ctx, "SELECT DISTINCT batch_id FROM deliveries WHERE status = 'sending' AND channel = $1", channel)
}

// SettleInterrupted implements delivery.SendStore.
func (db *DB) SettleInterrupted(
	ctx context.Context, batch domain.BatchID, decide func(domain.CampaignChannel, []domain.Delivery) []domain.Delivery,
) error {
	return db.inTx(ctx, func(tx *transaction) error {
		channels, err := lockChannels(ctx, tx, nil, batch)
		if err != nil {
			return err
		}
		for _, ch := range channels { // one, a batch belongs to one campaign
			rows, err := lockDeliveries(ctx, tx, "batch_id = $1 AND status = 'sending'", batch)
			if err != nil {
				return err
			}
			if err := db.settle(ctx, tx, ch, rows, decide(ch, rows)); err != nil {
				return err
			}
		}
		return nil
	})
}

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

// ClaimBatch implements delivery.SendStore.
func (db *DB) ClaimBatch(
	ctx context.Context, turn delivery.Turn, check func([]domain.Recipient) []domain.Delivery,
) error {
	return db.inTx(ctx, func(tx *transaction) error {
		ch, err := lockChannel(ctx, tx, turn.Campaign.ID, turn.Channel)
		if err != nil || !ch.IsSending() {
			return err
		}
		rows, err := lockDeliveries(ctx, tx, "id = ANY($1) AND status = 'pending'", turn.People)
		if err != nil {
			return err
		}
		people, err := recipients(ctx, tx, turn, rows)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE campaign_channels SET last_served_at = clock_timestamp()
			WHERE campaign_id = $1 AND channel = $2`, turn.Campaign.ID, turn.Channel); err != nil {
			return fmt.Errorf("noting the turn: %w", err)
		}
		return db.settle(ctx, tx, ch, rows, check(people))
	})
}

// recipients reads consent, address and rule in one query, just before sending. The rule uses the same
// SQL as the count, with its time windows still starting at the launch.
func recipients(
	ctx context.Context, tx *transaction, turn delivery.Turn, rows []domain.Delivery,
) ([]domain.Recipient, error) {
	customers := make([]domain.CustomerID, len(rows))
	position := make(map[domain.CustomerID]int, len(rows))
	people := make([]domain.Recipient, len(rows))
	for i, row := range rows {
		customers[i], position[row.CustomerID], people[i].Delivery = row.CustomerID, i, row
	}
	var args sqlArgs
	matching, err := segment(*turn.Campaign.Rule, *turn.Campaign.LaunchedAt, customers, &args)
	if err != nil {
		return nil, err
	}
	channel := args.add(turn.Channel)
	found, err := tx.Query(ctx, `WITH matching AS (SELECT c.id FROM customers c`+matching+`)
		SELECT c.id, k.allowed, blocked.reason IS NOT NULL, matching.id IS NOT NULL,
			CASE `+channel+`::text WHEN 'sms' THEN c.phone ELSE c.email END, c.first_name, c.last_name
		FROM customers c
		JOIN customer_consents k ON k.customer_id = c.id AND k.channel = `+channel+`
		LEFT JOIN matching ON matching.id = c.id `+openBlock+`
		WHERE c.id = ANY(`+args.add(customers)+`)`, args...)
	if err != nil {
		return nil, fmt.Errorf("checking recipients: %w", err)
	}
	var id domain.CustomerID
	var r domain.Recipient
	_, err = pgx.ForEachRow(found, []any{
		&id, &r.IsAllowed, &r.IsBlocked, &r.MatchesRule, &r.Address, &r.FirstName, &r.LastName,
	}, func() error {
		i := position[id]
		r.Delivery = people[i].Delivery
		people[i] = r
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("checking recipients: %w", err)
	}
	return people, nil // whoever was not found has no consent
}

// SaveTurn implements delivery.SendStore.
func (db *DB) SaveTurn(
	ctx context.Context, job delivery.Job, turn delivery.Turn, batch domain.BatchID,
	decide func(domain.CampaignChannel, []domain.Delivery) domain.TurnResult,
) error {
	return db.inTx(ctx, func(tx *transaction) error {
		ch, err := lockChannel(ctx, tx, turn.Campaign.ID, turn.Channel)
		if err != nil {
			return err
		}
		// A run that froze may find its people settled, on their way with a newer batch, or called unclear
		// by its replacement. Its answer is still the truth about this batch.
		rows, err := lockDeliveries(ctx, tx, "batch_id = $1 AND status IN ('sending', 'unknown')", batch)
		if err != nil {
			return err
		}
		result := decide(ch, rows)
		isCancelled := result.Cancel != nil && ch.IsSending()
		if isCancelled {
			ch.Cancel(*result.Cancel)
			if err := db.writeCancelled(ctx, tx, ch); err != nil {
				return err
			}
		}
		if err := db.settle(ctx, tx, ch, rows, result.Rows); err != nil {
			return err
		}
		if err := db.noteHealth(ctx, tx, turn.Channel, result); err != nil {
			return err
		}
		if isCancelled { // the job skips everybody still waiting
			args := river.CancelArgs{CampaignID: turn.Campaign.ID, Channel: turn.Channel}
			if err := db.jobs.Insert(ctx, tx, args); err != nil {
				return err
			}
		}
		return db.continueChain(ctx, tx, job, turn.Channel)
	})
}

// noteHealth pauses the channel or ends its series of failures. A new pause never shortens an old one.
func (db *DB) noteHealth(ctx context.Context, tx *transaction, channel domain.Channel, result domain.TurnResult) error {
	if result.IsHealthy {
		_, err := tx.Exec(ctx, "UPDATE channel_state SET consecutive_failures = 0 WHERE channel = $1 AND consecutive_failures > 0", channel)
		if err != nil {
			return fmt.Errorf("resetting failures: %w", err)
		}
	}
	if result.Interruption == nil {
		return nil
	}
	return db.pauseChannel(ctx, tx, channel, *result.Interruption)
}

func (db *DB) pauseChannel(ctx context.Context, tx *transaction, channel domain.Channel, why domain.Interruption) error {
	var failures int
	if err := tx.QueryRow(ctx, `UPDATE channel_state SET consecutive_failures = consecutive_failures + 1
		WHERE channel = $1 RETURNING consecutive_failures`, channel).Scan(&failures); err != nil {
		return fmt.Errorf("counting failures: %w", err)
	}
	wait := why.Wait(failures)
	tag, err := tx.Exec(ctx, `UPDATE channel_state SET pause_reason = $2, paused_until = clock_timestamp() + $3::interval
		WHERE channel = $1 AND (paused_until IS NULL OR paused_until < clock_timestamp() + $3::interval)`,
		channel, why.Reason, wait)
	if err != nil {
		return fmt.Errorf("pausing channel: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return nil
	}
	// The pause is part of the story of every campaign that waits for the channel.
	rows, err := tx.Query(ctx, "SELECT campaign_id FROM campaign_channels WHERE channel = $1 AND status = 'sending'", channel)
	if err != nil {
		return fmt.Errorf("looking for paused campaigns: %w", err)
	}
	campaigns, err := pgx.CollectRows(rows, pgx.RowTo[domain.CampaignID])
	if err != nil {
		return fmt.Errorf("looking for paused campaigns: %w", err)
	}
	tx.afterCommit(func() {
		for _, id := range campaigns {
			obs.Event(obs.Tag(ctx, obs.Campaign(id), obs.Channel(channel)), db.log, "channel_paused",
				zap.String("reason", string(why.Reason)), zap.Duration("for", wait))
		}
	})
	return nil
}

// EndTurn implements delivery.SendStore.
func (db *DB) EndTurn(ctx context.Context, job delivery.Job, channel domain.Channel) error {
	return db.inTx(ctx, func(tx *transaction) error { return db.continueChain(ctx, tx, job, channel) })
}

// continueChain is the only end of a send job. The job must be complete before the look at who waits:
// somebody added in between either is seen here or finds the way free for a job of their own.
func (db *DB) continueChain(ctx context.Context, tx *transaction, job delivery.Job, channel domain.Channel) error {
	isOurs, err := river.Current{ID: job.ID, Attempt: job.Attempt}.Complete(ctx, tx)
	if err != nil || !isOurs {
		return err
	}
	at, isDue, err := nextWork(ctx, tx, channel)
	if err != nil || at == nil {
		return err
	}
	if isDue { // a database clock slightly ahead of ours would send the job through River's slow scheduler
		at = &time.Time{}
	}
	return db.jobs.Follow(ctx, tx, river.SendArgs{Channel: channel}, *at)
}

// nextWork finds when the channel has something to do next. nil means never. People wait for the end of a
// pause; questions about unclear messages do not. Whoever is still on the way when no job runs belongs to
// an interrupted run and is due at once.
func nextWork(ctx context.Context, tx *transaction, channel domain.Channel) (at *time.Time, isDue bool, err error) {
	err = tx.QueryRow(ctx, `SELECT at, coalesce(at <= statement_timestamp(), false) FROM (
		SELECT least(CASE WHEN work.at IS NOT NULL THEN greatest(work.at, s.paused_until) END,
			(SELECT d.next_check_at FROM deliveries d WHERE d.channel = s.channel AND d.status = 'unknown'
				ORDER BY d.next_check_at LIMIT 1),
			CASE WHEN EXISTS (SELECT 1 FROM deliveries d WHERE d.channel = s.channel AND d.status = 'sending')
				THEN statement_timestamp() END) AS at
		FROM channel_state s CROSS JOIN LATERAL (
			SELECT min(CASE WHEN EXISTS (SELECT 1 FROM deliveries d WHERE d.channel = c.channel
					AND d.campaign_id = c.campaign_id AND d.status = 'pending' AND d.next_attempt_at IS NULL)
				THEN statement_timestamp()
				ELSE (SELECT d.next_attempt_at FROM deliveries d WHERE d.channel = c.channel
					AND d.campaign_id = c.campaign_id AND d.status = 'pending' AND d.next_attempt_at IS NOT NULL
					ORDER BY d.next_attempt_at LIMIT 1) END) AS at
			FROM campaign_channels c WHERE c.channel = s.channel AND c.status = 'sending') work
		WHERE s.channel = $1) next`, channel).Scan(&at, &isDue)
	if err != nil {
		return nil, false, fmt.Errorf("looking for waiting people: %w", err)
	}
	return at, isDue, nil
}

// WakeChannel implements delivery.SendStore.
func (db *DB) WakeChannel(ctx context.Context, channel domain.Channel) (isWoken bool, err error) {
	err = db.inTx(ctx, func(tx *transaction) error {
		isWoken, err = db.wakeChannel(ctx, tx, channel)
		return err
	})
	return isWoken, err
}

func (db *DB) wakeChannel(ctx context.Context, tx *transaction, channel domain.Channel) (isWoken bool, err error) {
	at, isDue, err := nextWork(ctx, tx, channel)
	if err != nil || at == nil {
		return false, err
	}
	args := river.SendArgs{Channel: channel}
	if !isDue {
		return false, db.jobs.InsertAt(ctx, tx, args, *at)
	}
	return db.jobs.Wake(ctx, tx, args)
}
