package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/infrastructure/river"
)

// ToggleConsents implements delivery.ToggleStore. Turning the same consent around twice would leave it
// wrong for good, because only the later change could be undone.
func (db *DB) ToggleConsents(ctx context.Context, customers int, revertAfter time.Duration) error {
	return db.inTx(ctx, func(tx *transaction) error {
		rows, err := tx.Query(ctx, `WITH waiting AS (
				SELECT (c->>'customer_id')::bigint AS customer_id, c->>'channel' AS channel
				FROM river.river_job j, jsonb_array_elements(j.args->'changes') c
				WHERE j.kind = $2 AND j.finalized_at IS NULL),
			chosen AS (SELECT customer_id, channel FROM (
					SELECT customer_id, channel, row_number() OVER (PARTITION BY customer_id ORDER BY random()) AS n FROM customer_consents k
					WHERE NOT EXISTS (SELECT 1 FROM waiting w WHERE w.customer_id = k.customer_id AND w.channel = k.channel)) one
				WHERE n = 1 ORDER BY random() LIMIT $1),
			locked AS (SELECT k.customer_id, k.channel FROM customer_consents k JOIN chosen USING (customer_id, channel)
				ORDER BY k.customer_id, k.channel FOR NO KEY UPDATE OF k)
			UPDATE customer_consents k SET allowed = NOT k.allowed, updated_at = clock_timestamp()
			FROM locked WHERE k.customer_id = locked.customer_id AND k.channel = locked.channel
			RETURNING k.customer_id, k.channel, k.allowed, k.updated_at`, customers, river.RevertConsentsArgs{}.Kind())
		if err != nil {
			return fmt.Errorf("toggling consents: %w", err)
		}
		consents, err := pgx.CollectRows(rows, pgx.RowToStructByPos[domain.Consent])
		if err != nil {
			return fmt.Errorf("toggling consents: %w", err)
		}
		changes := make([]domain.ConsentChange, len(consents))
		for i, c := range consents {
			changes[i] = c.Change()
		}
		return db.jobs.InsertAt(ctx, tx, river.RevertConsentsArgs{Changes: changes}, time.Now().Add(revertAfter))
	})
}

// RevertConsents implements delivery.ToggleStore.
func (db *DB) RevertConsents(ctx context.Context, changes []domain.ConsentChange) error {
	customers := make([]domain.CustomerID, len(changes))
	channels := make([]domain.Channel, len(changes))
	times := make([]time.Time, len(changes))
	for i, c := range changes {
		customers[i], channels[i], times[i] = c.CustomerID, c.Channel, c.UpdatedAt
	}
	_, err := db.pool.Exec(ctx, `WITH locked AS (SELECT k.customer_id, k.channel
			FROM customer_consents k JOIN unnest($1::bigint[], $2::text[], $3::timestamptz[]) AS c(customer_id, channel, updated_at)
				USING (customer_id, channel)
			WHERE k.updated_at = c.updated_at ORDER BY k.customer_id, k.channel FOR NO KEY UPDATE OF k)
		UPDATE customer_consents k SET allowed = NOT k.allowed, updated_at = clock_timestamp()
		FROM locked WHERE k.customer_id = locked.customer_id AND k.channel = locked.channel`, customers, channels, times)
	if err != nil {
		return fmt.Errorf("reverting consents: %w", err)
	}
	return nil
}

// WithdrawConsents implements delivery.Tx. It also renews the time of a consent that is closed already, so
// the toggler cannot open it.
func (tx *transaction) WithdrawConsents(ctx context.Context, consents []domain.Consent) error {
	if err := tx.enter(atConsents); err != nil {
		return err
	}
	customers, channels := make([]domain.CustomerID, len(consents)), make([]domain.Channel, len(consents))
	for i, c := range consents {
		customers[i], channels[i] = c.CustomerID, c.Channel
	}
	if _, err := tx.Exec(ctx, `WITH locked AS (SELECT customer_id, channel FROM customer_consents
			WHERE (customer_id, channel) IN (SELECT * FROM unnest($1::bigint[], $2::text[]))
			ORDER BY customer_id, channel FOR NO KEY UPDATE)
		UPDATE customer_consents k SET allowed = false, updated_at = clock_timestamp()
		FROM locked WHERE k.customer_id = locked.customer_id AND k.channel = locked.channel`, customers, channels); err != nil {
		return fmt.Errorf("closing consents: %w", err)
	}
	return nil
}
