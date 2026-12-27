package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/infrastructure/river"
)

// StoreEvents implements delivery.InboxStore.
func (db *DB) StoreEvents(ctx context.Context, events []domain.WebhookEvent) (int, error) {
	n := len(events)
	ids, deliveries, batches := make([]string, n), make([]domain.DeliveryID, n), make([]domain.BatchID, n)
	statuses, codes, times := make([]string, n), make([]string, n), make([]time.Time, n)
	for i, e := range events {
		ids[i], deliveries[i], batches[i] = e.ID, e.Result.Delivery, e.Result.Batch
		statuses[i], codes[i], times[i] = string(e.Result.Status), e.Result.Code, e.OccurredAt
	}
	fresh := 0
	err := db.inTx(ctx, func(tx *transaction) error {
		// In the order of the key, so two requests with the same events cannot block each other.
		tag, err := tx.Exec(ctx, `INSERT INTO webhook_events (event_id, delivery_id, batch_id, status, error_code, occurred_at)
			SELECT id, delivery, batch, status, nullif(code, ''), at
			FROM unnest($1::text[], $2::uuid[], $3::uuid[], $4::text[], $5::text[], $6::timestamptz[]) AS e(id, delivery, batch, status, code, at)
			ORDER BY id ON CONFLICT DO NOTHING`, ids, deliveries, batches, statuses, codes, times)
		if err != nil {
			return fmt.Errorf("storing webhook events: %w", err)
		}
		if fresh = int(tag.RowsAffected()); fresh == 0 {
			return nil
		}
		return db.jobs.Insert(ctx, tx, river.ProcessWebhooksArgs{})
	})
	return fresh, err
}

// WakeResults implements delivery.ResultStore. An event stored while the job was ending has no job.
func (db *DB) WakeResults(ctx context.Context) error {
	return db.inTx(ctx, func(tx *transaction) error {
		var isWaiting bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM webhook_events WHERE processed_at IS NULL)").Scan(&isWaiting); err != nil {
			return fmt.Errorf("looking for webhook events: %w", err)
		}
		if !isWaiting {
			return nil
		}
		return db.jobs.Insert(ctx, tx, river.ProcessWebhooksArgs{})
	})
}

// TakeEvents implements delivery.Tx. Another worker's events are passed over, not waited for.
func (tx *transaction) TakeEvents(ctx context.Context, limit int) ([]domain.WebhookEvent, error) {
	if err := tx.enter(atEvents); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT event_id, occurred_at, delivery_id, batch_id, status, coalesce(error_code, '')
		FROM webhook_events WHERE processed_at IS NULL ORDER BY received_at LIMIT $1 FOR UPDATE SKIP LOCKED`, limit)
	if err != nil {
		return nil, fmt.Errorf("taking webhook events: %w", err)
	}
	var ids []string
	events, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (e domain.WebhookEvent, err error) {
		err = row.Scan(&e.ID, &e.OccurredAt, &e.Result.Delivery, &e.Result.Batch, &e.Result.Status, &e.Result.Code)
		ids = append(ids, e.ID)
		return e, err
	})
	if err != nil {
		return nil, fmt.Errorf("taking webhook events: %w", err)
	}
	if len(events) == 0 {
		return nil, nil
	}
	if _, err := tx.Exec(ctx, "UPDATE webhook_events SET processed_at = now() WHERE event_id = ANY($1)", ids); err != nil {
		return nil, fmt.Errorf("closing webhook events: %w", err)
	}
	return events, nil
}
