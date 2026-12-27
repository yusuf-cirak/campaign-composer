package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"smart-campaign-composer/internal/domain"
)

// CustomerIDs lists the customers a rule selects, whatever their consent.
func (db *DB) CustomerIDs(ctx context.Context, rule domain.Rule) ([]int64, error) {
	var args sqlArgs
	matching, err := segment(rule, time.Now(), nil, &args)
	if err != nil {
		return nil, err
	}
	rows, err := db.pool.Query(ctx, "SELECT c.id FROM customers c"+matching+" ORDER BY c.id", args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}
