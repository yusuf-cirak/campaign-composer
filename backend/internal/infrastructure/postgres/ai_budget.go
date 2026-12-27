package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"smart-campaign-composer/internal/domain"
)

// ReserveBudget checks and reserves in one statement, so parallel calls cannot pass the limit together.
func (db *DB) ReserveBudget(ctx context.Context, usd, dailyLimit float64) (domain.AIBudget, bool, error) {
	reserved := domain.AIBudget{ReservedUSD: usd}
	err := db.pool.QueryRow(ctx, `INSERT INTO ai_budget AS b (day, reserved_usd)
		SELECT (now() AT TIME ZONE 'UTC')::date, $1::float8 WHERE $1::float8 <= $2::float8
		ON CONFLICT (day) DO UPDATE SET reserved_usd = b.reserved_usd + excluded.reserved_usd
			WHERE b.reserved_usd + b.spent_usd + excluded.reserved_usd <= $2::float8::numeric
		RETURNING day`, usd, dailyLimit).Scan(&reserved.Day)
	if errors.Is(err, pgx.ErrNoRows) {
		return reserved, false, nil
	}
	if err != nil {
		return reserved, false, fmt.Errorf("reserving ai budget: %w", err)
	}
	return reserved, true, nil
}

// settleBudget replaces a reservation by what the call has really cost.
func settleBudget(ctx context.Context, tx *transaction, b domain.AIBudget) error {
	if b.ReservedUSD == 0 {
		return nil
	}
	if _, err := tx.Exec(ctx, `UPDATE ai_budget SET reserved_usd = reserved_usd - $2::float8::numeric(12, 6),
		spent_usd = spent_usd + $3::float8::numeric(12, 6) WHERE day = $1`, b.Day, b.ReservedUSD, b.SpentUSD); err != nil {
		return fmt.Errorf("settling the ai budget: %w", err)
	}
	return nil
}
