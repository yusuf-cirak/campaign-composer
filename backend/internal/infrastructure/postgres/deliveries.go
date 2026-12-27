package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"smart-campaign-composer/internal/application/delivery"
	"smart-campaign-composer/internal/domain"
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

// DueBatches implements delivery.ResultStore.
func (db *DB) DueBatches(ctx context.Context, channel domain.Channel, limit int) ([]domain.BatchID, error) {
	return db.batches(ctx, `SELECT batch_id FROM deliveries
		WHERE next_check_at <= statement_timestamp() AND status = 'provider_sent' AND channel = $1
		GROUP BY batch_id ORDER BY min(next_check_at) LIMIT $2`, channel, limit)
}

// UnclearBatches implements delivery.ResultStore.
func (db *DB) UnclearBatches(ctx context.Context, channel domain.Channel, limit int) ([]domain.BatchID, error) {
	return db.batches(ctx, `SELECT batch_id FROM deliveries WHERE status = 'unknown' AND channel = $1
		AND next_check_at <= statement_timestamp() GROUP BY batch_id ORDER BY min(next_check_at) LIMIT $2`, channel, limit)
}

func (db *DB) batches(ctx context.Context, sql string, args ...any) ([]domain.BatchID, error) {
	rows, err := db.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("looking for batches: %w", err)
	}
	list, err := pgx.CollectRows(rows, pgx.RowTo[domain.BatchID])
	if err != nil {
		return nil, fmt.Errorf("looking for batches: %w", err)
	}
	return list, nil
}

// AddRecipients implements delivery.Tx. The time windows of the rule start at the launch.
func (tx *transaction) AddRecipients(
	ctx context.Context, c domain.Campaign,
) (targets map[domain.Channel]int64, unique int64, err error) {
	if err := tx.enter(atDeliveries); err != nil {
		return nil, 0, err
	}
	s := c.State()
	// The deliveries refer to these rows. Their real values follow once the people are counted.
	if _, err := tx.Exec(ctx, `INSERT INTO campaign_channels (campaign_id, channel, status, target_count)
		SELECT $1, unnest($2::text[]), 'sending', 0`, s.ID, s.Channels); err != nil {
		return nil, 0, fmt.Errorf("creating channels: %w", err)
	}
	var args sqlArgs
	matching, err := segment(*s.Rule, *s.LaunchedAt, nil, &args)
	if err != nil {
		return nil, 0, err
	}
	sql := audience(matching) + `, added AS (
	INSERT INTO deliveries (campaign_id, customer_id, channel, status)
	SELECT ` + args.add(s.ID) + `, id, channel, ` + args.add(domain.Pending) + ` FROM people
	WHERE ` + isReached(s.Channels, s.IncludeBlocked, &args) + ` ORDER BY id, channel
	ON CONFLICT DO NOTHING RETURNING customer_id, channel)
SELECT coalesce(channel, ''), count(*), count(DISTINCT customer_id) FROM added GROUP BY GROUPING SETS ((channel), ())`
	rows, err := tx.Query(ctx, sql, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("writing deliveries: %w", err)
	}
	targets = map[domain.Channel]int64{}
	var channel domain.Channel
	var count, people int64
	_, err = pgx.ForEachRow(rows, []any{&channel, &count, &people}, func() error {
		if channel == "" { // the total row
			unique = people
		} else {
			targets[channel] = count
		}
		return nil
	})
	if err != nil {
		return nil, 0, fmt.Errorf("writing deliveries: %w", err)
	}
	for channel, n := range targets {
		tx.unsettled[channelKey{s.ID, channel}] = int(n)
	}
	return targets, unique, nil
}

// LockWaiting implements delivery.Tx.
func (tx *transaction) LockWaiting(ctx context.Context, people []domain.DeliveryID) ([]domain.Delivery, error) {
	if err := tx.enter(atDeliveries); err != nil {
		return nil, err
	}
	return lockDeliveries(ctx, tx, "id = ANY($1) AND status = 'pending'", people)
}

// EndWaiting implements delivery.Tx. The lock of the channel keeps everybody else away from the people.
func (tx *transaction) EndWaiting(
	ctx context.Context, ch domain.CampaignChannel, end domain.Ending, limit int,
) ([]domain.StatusCount, error) {
	if err := tx.enter(atDeliveries); err != nil {
		return nil, err
	}
	s := ch.State()
	rows, err := tx.Query(ctx, `WITH ended AS (
			UPDATE deliveries SET status = $4, reason = $5, next_attempt_at = NULL, next_check_at = NULL
			WHERE id IN (SELECT id FROM deliveries WHERE channel = $1 AND campaign_id = $2 AND status = 'pending' LIMIT $3)
			RETURNING old.status, old.reason)
		SELECT status, reason, count(*) FROM ended GROUP BY status, reason`, s.Channel, s.CampaignID, limit, end.Status, end.Reason)
	if err != nil {
		return nil, fmt.Errorf("ending everybody who waits: %w", err)
	}
	before, err := pgx.CollectRows(rows, pgx.RowToStructByPos[domain.StatusCount])
	if err != nil {
		return nil, fmt.Errorf("ending everybody who waits: %w", err)
	}
	for _, n := range before {
		tx.unsettled[channelKey{s.CampaignID, s.Channel}] += int(n.Count)
	}
	return before, nil
}

// LockBatch implements delivery.Tx.
func (tx *transaction) LockBatch(
	ctx context.Context, batch domain.BatchID, states ...domain.DeliveryStatus,
) ([]domain.Delivery, error) {
	if err := tx.enter(atDeliveries); err != nil {
		return nil, err
	}
	return lockDeliveries(ctx, tx, "batch_id = $1 AND status = ANY($2)", batch, states)
}

// LockReported implements delivery.Tx.
func (tx *transaction) LockReported(
	ctx context.Context, ch domain.CampaignChannel, batch domain.BatchID, people []domain.DeliveryID,
) ([]domain.Delivery, error) {
	if err := tx.enter(atDeliveries); err != nil {
		return nil, err
	}
	s := ch.State()
	return lockDeliveries(ctx, tx, "(id = ANY($1) OR batch_id = $2) AND campaign_id = $3 AND channel = $4",
		people, batch, s.CampaignID, s.Channel)
}

// CountBatches implements delivery.Tx.
func (tx *transaction) CountBatches(
	ctx context.Context, batches []domain.BatchID,
) (map[domain.BatchID][]domain.StatusCount, error) {
	rows, err := tx.Query(ctx, `SELECT batch_id, status, reason, count(*) FROM deliveries
		WHERE batch_id = ANY($1) GROUP BY batch_id, status, reason`, batches)
	if err != nil {
		return nil, fmt.Errorf("counting batches: %w", err)
	}
	counts := map[domain.BatchID][]domain.StatusCount{}
	var batch domain.BatchID
	var c domain.StatusCount
	if _, err := pgx.ForEachRow(rows, []any{&batch, &c.Status, &c.Reason, &c.Count}, func() error {
		counts[batch] = append(counts[batch], c)
		return nil
	}); err != nil {
		return nil, fmt.Errorf("counting batches: %w", err)
	}
	return counts, nil
}

// Recipients implements delivery.Tx. It reads consent, address and rule in one query, just before sending.
// The rule uses the same SQL as the count, with its time windows still starting at the launch.
func (tx *transaction) Recipients(
	ctx context.Context, turn delivery.Turn, rows []domain.Delivery,
) ([]domain.Recipient, error) {
	if err := tx.enter(atDeliveries); err != nil {
		return nil, err
	}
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

// SaveDeliveries implements delivery.Tx.
func (tx *transaction) SaveDeliveries(ctx context.Context, rows []domain.Delivery) error {
	if err := tx.enter(atDeliveries); err != nil {
		return err
	}
	for _, d := range rows {
		tx.unsettled[channelKey{d.CampaignID, d.Channel}]++
	}
	return writeDeliveries(ctx, tx, rows)
}

func lockDeliveries(ctx context.Context, tx *transaction, condition string, args ...any) ([]domain.Delivery, error) {
	rows, err := tx.Query(ctx, `SELECT id, campaign_id, channel, customer_id, status, reason, attempts, ambiguous_attempts, not_found_answers,
		next_attempt_at, batch_id, provider_sent_at, next_check_at FROM deliveries WHERE `+condition+` ORDER BY id FOR NO KEY UPDATE`, args...)
	if err != nil {
		return nil, fmt.Errorf("locking deliveries: %w", err)
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[domain.Delivery])
	if err != nil {
		return nil, fmt.Errorf("locking deliveries: %w", err)
	}
	return list, nil
}

func writeDeliveries(ctx context.Context, tx *transaction, rows []domain.Delivery) error {
	if len(rows) == 0 {
		return nil
	}
	tag, err := tx.Exec(ctx, `UPDATE deliveries d SET status = n.status, reason = n.reason, attempts = n.attempts,
		ambiguous_attempts = n.ambiguous, next_attempt_at = n.next_attempt, batch_id = n.batch,
		provider_sent_at = n.sent, next_check_at = n.next_check, not_found_answers = n.not_found
		FROM unnest($1::uuid[], $2::text[], $3::text[], $4::int[], $5::int[], $6::timestamptz[], $7::uuid[],
			$8::timestamptz[], $9::timestamptz[], $10::int[])
			AS n(id, status, reason, attempts, ambiguous, next_attempt, batch, sent, next_check, not_found)
		WHERE d.id = n.id`,
		column(rows, func(d domain.Delivery) domain.DeliveryID { return d.ID }),
		column(rows, func(d domain.Delivery) string { return string(d.Status) }),
		column(rows, func(d domain.Delivery) string { return d.Reason }),
		column(rows, func(d domain.Delivery) int { return d.Attempts }),
		column(rows, func(d domain.Delivery) int { return d.AmbiguousAttempts }),
		column(rows, func(d domain.Delivery) *time.Time { return d.NextAttemptAt }),
		column(rows, func(d domain.Delivery) *domain.BatchID { return d.BatchID }),
		column(rows, func(d domain.Delivery) *time.Time { return d.ProviderSentAt }),
		column(rows, func(d domain.Delivery) *time.Time { return d.NextCheckAt }),
		column(rows, func(d domain.Delivery) int { return d.NotFoundAnswers }))
	if err != nil {
		return fmt.Errorf("writing deliveries: %w", err)
	}
	if tag.RowsAffected() != int64(len(rows)) {
		return fmt.Errorf("wrote %d of %d deliveries", tag.RowsAffected(), len(rows))
	}
	return nil
}

func column[R, T any](rows []R, value func(R) T) []T {
	values := make([]T, len(rows))
	for i, row := range rows {
		values[i] = value(row)
	}
	return values
}
