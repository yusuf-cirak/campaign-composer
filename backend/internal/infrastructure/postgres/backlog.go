package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"smart-campaign-composer/internal/application/delivery"
	"smart-campaign-composer/internal/domain"
)

// Backlog implements delivery.BacklogStore. It adds up the counters instead of reading every person.
func (db *DB) Backlog(ctx context.Context) (delivery.Backlog, error) {
	b := delivery.Backlog{Open: map[domain.Channel]map[domain.DeliveryStatus]int64{}}
	rows, err := db.pool.Query(ctx, `SELECT channel, status, sum(count)::bigint FROM campaign_stats
		WHERE status = ANY($1) GROUP BY channel, status`, domain.OpenStatuses)
	if err != nil {
		return b, fmt.Errorf("reading the backlog: %w", err)
	}
	var channel domain.Channel
	var status domain.DeliveryStatus
	var count int64
	if _, err := pgx.ForEachRow(rows, []any{&channel, &status, &count}, func() error {
		if b.Open[channel] == nil {
			b.Open[channel] = map[domain.DeliveryStatus]int64{}
		}
		b.Open[channel][status] = count
		return nil
	}); err != nil {
		return b, fmt.Errorf("reading the backlog: %w", err)
	}
	var seconds float64
	if err := db.pool.QueryRow(ctx, `SELECT coalesce(extract(epoch FROM now() - min(scheduled_at)), 0)::float8 FROM river.river_job
		WHERE state IN ('available', 'retryable', 'scheduled') AND scheduled_at <= now()`).Scan(&seconds); err != nil {
		return b, fmt.Errorf("reading the oldest job: %w", err)
	}
	b.OldestJob = time.Duration(seconds * float64(time.Second))
	rows, err = db.pool.Query(ctx, "SELECT channel, pause_reason, paused_until, consecutive_failures FROM channel_state")
	if err != nil {
		return b, fmt.Errorf("reading the send chains: %w", err)
	}
	b.Chains, err = pgx.CollectRows(rows, pgx.RowToStructByPos[domain.SendChainState])
	if err != nil {
		return b, fmt.Errorf("reading the send chains: %w", err)
	}
	return b, nil
}
