// Package postgres holds all SQL, the migrations and the transactions.
package postgres

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"time"

	"github.com/exaring/otelpgx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"

	"smart-campaign-composer/internal/infrastructure/river"
)

// DB runs the use cases' writes, each in one transaction.
type DB struct {
	pool *pgxpool.Pool
	jobs *river.Jobs
	log  *zap.Logger
}

func New(pool *pgxpool.Pool, jobs *river.Jobs, log *zap.Logger) *DB {
	return &DB{pool: pool, jobs: jobs, log: log}
}

// Open connects lazily: the first query dials.
func Open(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, errors.New("invalid database url") // pgx's message may hold the password
	}
	const maxConns = 20
	cfg.MaxConns = maxConns
	// pgx has no limit of its own: one connection that hangs while it opens would hold its request for ever.
	const connectTimeout = 5 * time.Second
	cfg.ConnConfig.ConnectTimeout = connectTimeout
	cfg.ConnConfig.Tracer = otelpgx.NewTracer(
		otelpgx.WithDisableConnectionDetailsInAttributes(),
	)
	cfg.AfterConnect = func(_ context.Context, conn *pgx.Conn) error {
		conn.TypeMap().RegisterType(&pgtype.Type{Name: "jsonb", OID: pgtype.JSONBOID, Codec: &pgtype.JSONBCodec{
			Marshal:   func(v any) ([]byte, error) { return json.Marshal(v) },
			Unmarshal: func(b []byte, v any) error { return json.Unmarshal(b, v) },
		}})
		return nil
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("creating pool: %w", err)
	}
	return pool, nil
}

// transaction remembers what to report, so that nothing undone is ever logged or counted.
type transaction struct {
	pgx.Tx
	reports []func()
}

func (tx *transaction) afterCommit(report func()) { tx.reports = append(tx.reports, report) }

// inTx commits only when run succeeds.
func (db *DB) inTx(ctx context.Context, run func(*transaction) error) error {
	var tx transaction
	err := pgx.BeginFunc(ctx, db.pool, func(raw pgx.Tx) error {
		tx.Tx = raw
		return run(&tx)
	})
	if err != nil {
		return err
	}
	for _, report := range tx.reports {
		report()
	}
	return nil
}
