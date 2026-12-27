package postgres

import (
	"context"
	"embed"
	"fmt"
	"io/fs"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"

	"smart-campaign-composer/internal/infrastructure/river"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// Seeder fills an empty customer table inside one transaction.
type Seeder func(ctx context.Context, tx pgx.Tx) error

const migrationLock = 7_202_612 // any constant shared by all processes

// Migrate prepares the database. Every process calls it on startup and one of them does the work.
func Migrate(ctx context.Context, pool *pgxpool.Pool, seed Seeder) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("connecting for migration: %w", err)
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock($1)", migrationLock); err != nil {
		return fmt.Errorf("taking migration lock: %w", err)
	}
	// A cancelled ctx must not leave a pooled connection holding the lock.
	defer func() { _, _ = conn.Exec(context.WithoutCancel(ctx), "SELECT pg_advisory_unlock($1)", migrationLock) }()

	if err := migrateApp(ctx, pool); err != nil {
		return err
	}
	if err := migrateRiver(ctx, pool); err != nil {
		return err
	}
	return seedOnce(ctx, pool, seed)
}

func migrateApp(ctx context.Context, pool *pgxpool.Pool) error {
	files, err := fs.Sub(migrationFiles, "migrations")
	if err != nil {
		return fmt.Errorf("reading migrations: %w", err)
	}
	db := stdlib.OpenDBFromPool(pool)
	defer func() { _ = db.Close() }()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, files)
	if err != nil {
		return fmt.Errorf("loading migrations: %w", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		return fmt.Errorf("applying migrations: %w", err)
	}
	return nil
}

func migrateRiver(ctx context.Context, pool *pgxpool.Pool) error {
	if _, err := pool.Exec(ctx, "CREATE SCHEMA IF NOT EXISTS "+river.Schema); err != nil {
		return fmt.Errorf("creating river schema: %w", err)
	}
	migrator, err := rivermigrate.New(riverpgxv5.New(pool), &rivermigrate.Config{Schema: river.Schema})
	if err != nil {
		return fmt.Errorf("loading river migrations: %w", err)
	}
	if _, err := migrator.Migrate(ctx, rivermigrate.DirectionUp, nil); err != nil {
		return fmt.Errorf("applying river migrations: %w", err)
	}
	return nil
}

func seedOnce(ctx context.Context, pool *pgxpool.Pool, seed Seeder) error {
	if seed == nil {
		return nil
	}
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		var isSeeded bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT FROM customers)").Scan(&isSeeded); err != nil {
			return fmt.Errorf("checking for customers: %w", err)
		}
		if isSeeded {
			return nil
		}
		if err := seed(ctx, tx); err != nil {
			return fmt.Errorf("seeding: %w", err)
		}
		return nil
	})
}
