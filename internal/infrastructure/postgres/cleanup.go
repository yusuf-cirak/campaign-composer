package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// DeleteOld implements delivery.CleanupStore.
func (db *DB) DeleteOld(ctx context.Context, before time.Time, limit int) (bool, error) {
	var hasMore bool
	err := db.inTx(ctx, func(tx pgx.Tx) error {
		deliveries, err := tx.Exec(ctx, `
			DELETE FROM deliveries WHERE id IN (
				SELECT d.id FROM deliveries d JOIN campaigns c ON c.id = d.campaign_id
				WHERE c.status = 'completed' AND c.finished_at < $1
				ORDER BY d.id LIMIT $2 FOR UPDATE OF d SKIP LOCKED)`, before, limit)
		if err != nil {
			return fmt.Errorf("deleting old deliveries: %w", err)
		}
		events, err := tx.Exec(ctx, `
			DELETE FROM webhook_events WHERE event_id IN (
				SELECT event_id FROM webhook_events WHERE processed_at < $1
				ORDER BY event_id LIMIT $2 FOR UPDATE SKIP LOCKED)`, before, limit)
		if err != nil {
			return fmt.Errorf("deleting old webhook events: %w", err)
		}
		hasMore = deliveries.RowsAffected() == int64(limit) || events.RowsAffected() == int64(limit)
		return nil
	})
	return hasMore, err
}
