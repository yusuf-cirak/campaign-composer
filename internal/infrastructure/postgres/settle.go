package postgres

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"go.uber.org/zap"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/obs"
)

// Everything that changes deliveries after the preparation goes through this file (D55): lock the
// channel, read the rows in a separate statement, decide, settle. Settling closes what is finished.

func lockChannel(
	ctx context.Context, tx *transaction, id domain.CampaignID, channel domain.Channel,
) (domain.CampaignChannel, error) {
	s := domain.CampaignChannelState{CampaignID: id, Channel: channel}
	err := tx.QueryRow(ctx, `SELECT status, target_count, cancel_reason, finished_at FROM campaign_channels
		WHERE campaign_id = $1 AND channel = $2 FOR NO KEY UPDATE`, id, channel).
		Scan(&s.Status, &s.Target, &s.CancelReason, &s.FinishedAt)
	if err != nil {
		return domain.CampaignChannel{}, fmt.Errorf("locking channel: %w", err)
	}
	return domain.RestoreCampaignChannel(s)
}

// lockChannels locks the channels of these deliveries, or of a batch, in the order of their key.
func lockChannels(
	ctx context.Context, tx *transaction, ids []domain.DeliveryID, batch domain.BatchID,
) ([]domain.CampaignChannel, error) {
	rows, err := tx.Query(ctx, `SELECT campaign_id, channel, status, target_count, cancel_reason, finished_at FROM campaign_channels
		WHERE (campaign_id, channel) IN (SELECT campaign_id, channel FROM deliveries WHERE id = ANY($1) OR batch_id = $2)
		ORDER BY campaign_id, channel FOR NO KEY UPDATE`, ids, batch)
	if err != nil {
		return nil, fmt.Errorf("locking channels: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.CampaignChannel, error) {
		s, err := pgx.RowToStructByPos[domain.CampaignChannelState](row)
		if err != nil {
			return domain.CampaignChannel{}, err
		}
		return domain.RestoreCampaignChannel(s)
	})
}

func lockDeliveries(ctx context.Context, tx *transaction, condition string, args ...any) ([]domain.Delivery, error) {
	rows, err := tx.Query(ctx, `SELECT id, customer_id, status, reason, attempts, ambiguous_attempts, not_found_answers,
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

// settle writes the new state of locked rows, moves the counters by exactly what changed and closes the
// channel and the campaign when nothing is left to do.
func (db *DB) settle(ctx context.Context, tx *transaction, ch domain.CampaignChannel, before, after []domain.Delivery) error {
	if err := writeDeliveries(ctx, tx, after); err != nil {
		return err
	}
	if err := moveCounters(ctx, tx, ch.State(), before, after); err != nil {
		return err
	}
	return db.closeIfDone(ctx, tx, ch)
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

func column[T any](rows []domain.Delivery, value func(domain.Delivery) T) []T {
	values := make([]T, len(rows))
	for i, row := range rows {
		values[i] = value(row)
	}
	return values
}

type counter struct {
	status domain.DeliveryStatus
	reason string
}

func moveCounters(
	ctx context.Context, tx *transaction, ch domain.CampaignChannelState, before, after []domain.Delivery,
) error {
	change := map[counter]int64{}
	for _, d := range before {
		change[counter{d.Status, d.Reason}]--
	}
	for _, d := range after {
		change[counter{d.Status, d.Reason}]++
	}
	keys := slices.SortedFunc(maps.Keys(change), func(a, b counter) int {
		return cmp.Or(cmp.Compare(a.status, b.status), cmp.Compare(a.reason, b.reason))
	})
	for _, key := range keys {
		sql := `INSERT INTO campaign_stats AS s (campaign_id, channel, status, reason, count) VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (campaign_id, channel, status, reason) DO UPDATE SET count = s.count + excluded.count`
		switch n := change[key]; {
		case n == 0:
			continue
		case n < 0: // an insert would trip over the check that no counter is negative
			sql = `UPDATE campaign_stats SET count = count + $5
				WHERE campaign_id = $1 AND channel = $2 AND status = $3 AND reason = $4`
		}
		if _, err := tx.Exec(ctx, sql, ch.CampaignID, ch.Channel, key.status, key.reason, change[key]); err != nil {
			return fmt.Errorf("moving counters: %w", err)
		}
	}
	return nil
}

// closeIfDone comes last in every transaction that holds the channel's lock. Without the lock the last
// two results would each see the other one as still open.
func (db *DB) closeIfDone(ctx context.Context, tx *transaction, ch domain.CampaignChannel) error {
	counts, err := readCounters(ctx, tx, ch.State())
	if err != nil {
		return err
	}
	now := time.Now()
	if !ch.Close(counts, now) {
		return nil
	}
	if err := writeChannel(ctx, tx, ch); err != nil {
		return err
	}
	s := ch.State()
	ctx = obs.Tag(ctx, obs.Campaign(s.CampaignID))
	if s.Status == domain.ChannelCompleted {
		tx.afterCommit(func() { obs.Event(obs.Tag(ctx, obs.Channel(s.Channel)), db.log, "channel_completed") })
	}
	c, err := scanCampaign(tx.QueryRow(ctx,
		"SELECT "+campaignColumns+" FROM campaigns WHERE id = $1 FOR NO KEY UPDATE", s.CampaignID))
	if err != nil {
		return err
	}
	var isOpen bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM campaign_channels
		WHERE campaign_id = $1 AND status IN ('sending', 'cancelling'))`, s.CampaignID).Scan(&isOpen); err != nil {
		return fmt.Errorf("looking for open channels: %w", err)
	}
	if isOpen {
		return nil
	}
	c.Complete(now)
	if isSaved, err := saveCampaign(ctx, tx, c); err != nil || !isSaved {
		return cmp.Or(err, errNoChange)
	}
	tx.afterCommit(func() { obs.Event(ctx, db.log, "completed") })
	return nil
}

// writeCancelled saves a channel that has just been cancelled. The caller queues the job that skips
// everybody still waiting.
func (db *DB) writeCancelled(ctx context.Context, tx *transaction, ch domain.CampaignChannel) error {
	if err := writeChannel(ctx, tx, ch); err != nil {
		return err
	}
	s := ch.State()
	tx.afterCommit(func() {
		obs.Event(obs.Tag(ctx, obs.Campaign(s.CampaignID), obs.Channel(s.Channel)), db.log, "channel_cancelled",
			zap.String("reason", string(*s.CancelReason)))
		obs.Count(ctx, obs.Cancellations, 1, "channel", string(s.Channel), "reason", string(*s.CancelReason))
	})
	return nil
}

func readCounters(ctx context.Context, tx *transaction, s domain.CampaignChannelState) ([]domain.StatusCount, error) {
	rows, err := tx.Query(ctx, "SELECT status, reason, count FROM campaign_stats WHERE campaign_id = $1 AND channel = $2",
		s.CampaignID, s.Channel)
	if err != nil {
		return nil, fmt.Errorf("reading counters: %w", err)
	}
	counts, err := pgx.CollectRows(rows, pgx.RowToStructByPos[domain.StatusCount])
	if err != nil {
		return nil, fmt.Errorf("reading counters: %w", err)
	}
	return counts, nil
}

func writeChannel(ctx context.Context, tx *transaction, ch domain.CampaignChannel) error {
	s := ch.State()
	if _, err := tx.Exec(ctx, `UPDATE campaign_channels SET status = $3, cancel_reason = $4, finished_at = $5
		WHERE campaign_id = $1 AND channel = $2`, s.CampaignID, s.Channel, s.Status, s.CancelReason, s.FinishedAt); err != nil {
		return fmt.Errorf("writing channel: %w", err)
	}
	return nil
}
