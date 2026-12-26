package postgres_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/infrastructure/postgres"
	"smart-campaign-composer/internal/test/testkit"
)

func TestMigrate_ConcurrentStartsRunItOnce(t *testing.T) {
	t.Parallel()
	db := testkit.BlankDB(t)
	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() {
			if err := postgres.Migrate(t.Context(), db.Pool, postgres.Seed); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if n := testkit.Query[int](t, db, "SELECT count(*) FROM goose_db_version WHERE version_id = 1"); n != 1 {
		t.Errorf("the schema migration ran %d times, want 1", n)
	}
	if n := testkit.Query[int](t, db, "SELECT count(*) FROM customers"); n != 10_000 {
		t.Errorf("%d customers, want 10000", n)
	}
	if n := testkit.Query[int](t, db, `SELECT count(*) FROM pg_tables
		WHERE (tablename LIKE 'river%') <> (schemaname = 'river') AND schemaname IN ('river', 'public')`); n != 0 {
		t.Errorf("%d tables are in the wrong schema", n)
	}
	if v := testkit.Query[int](t, db, "SELECT current_setting('server_version_num')::int / 10000"); v != 18 {
		t.Errorf("postgres %d, want 18", v)
	}
}

func TestMigrate_KeepsExistingCustomers(t *testing.T) {
	t.Parallel()
	db := testkit.NewDB(t, testkit.Seeded)
	testkit.Exec(t, db, "UPDATE customers SET city = 'Moved' WHERE id = 1")
	if err := postgres.Migrate(t.Context(), db.Pool, postgres.Seed); err != nil {
		t.Fatal(err)
	}
	if city := testkit.Query[string](t, db, "SELECT city FROM customers WHERE id = 1"); city != "Moved" {
		t.Error("a restart loaded the seed again")
	}
}

func TestMigrate_InterruptedSeedLeavesNothing(t *testing.T) {
	t.Parallel()
	db := testkit.BlankDB(t)
	err := postgres.Migrate(t.Context(), db.Pool, func(ctx context.Context, tx pgx.Tx) error {
		if err := postgres.Seed(ctx, tx); err != nil {
			return err
		}
		// Killing the session is what the server sees when the process dies.
		return tx.Conn().Close(ctx)
	})
	if err == nil {
		t.Fatal("the seed survived a lost connection")
	}
	if n := testkit.Query[int](t, db, "SELECT count(*) FROM customers"); n != 0 {
		t.Errorf("%d customers were left behind", n)
	}
	if err := postgres.Migrate(t.Context(), db.Pool, postgres.Seed); err != nil {
		t.Fatal(err)
	}
	if n := testkit.Query[int](t, db, "SELECT count(*) FROM customers"); n != 10_000 {
		t.Errorf("%d customers after the next start, want 10000", n)
	}
}

func TestNewDB_TestsDoNotSeeEachOther(t *testing.T) {
	t.Parallel()
	first, second := testkit.NewDB(t, testkit.Seeded), testkit.NewDB(t, testkit.Seeded)
	testkit.Exec(t, first, "UPDATE customers SET city = 'Mine' WHERE id = 1")
	if city := testkit.Query[string](t, second, "SELECT city FROM customers WHERE id = 1"); city == "Mine" {
		t.Error("the change is visible in another test's database")
	}
}

func TestID_RoundTripsThroughPostgres(t *testing.T) {
	t.Parallel()
	db := testkit.NewDB(t, testkit.Empty)
	want := []domain.BatchID{domain.NewBatchID(), domain.NewBatchID()}
	var one domain.BatchID
	var many []domain.BatchID
	var missing *domain.BatchID
	err := db.QueryRow(t.Context(), "SELECT $1::uuid, $2::uuid[], NULL::uuid", want[0], want).Scan(&one, &many, &missing)
	if err != nil {
		t.Fatal(err)
	}
	if one != want[0] || len(many) != 2 || many[1] != want[1] || missing != nil {
		t.Errorf("got %v %v %v, want %v", one, many, missing, want)
	}
}

func TestSchema_RejectsContradictions(t *testing.T) {
	t.Parallel()
	db := testkit.NewDB(t, testkit.Seeded)
	campaign, owner := domain.NewID[struct{}](), domain.NewOwnerID()
	testkit.Exec(t, db, `INSERT INTO campaigns (id, owner_id, prompt, status, rule) VALUES ($1, $2, 'x', 'ready', '{}')`,
		campaign, owner)
	testkit.Exec(t, db, `INSERT INTO campaign_channels (campaign_id, channel, status, target_count)
		VALUES ($1, 'sms', 'sending', 1)`, campaign)
	for name, sql := range map[string]string{
		"failed without a stage":      "UPDATE campaigns SET status = 'failed' WHERE id = $1",
		"stage on a ready campaign":   "UPDATE campaigns SET failure_stage = 'rule', failure_code = 'x' WHERE id = $1",
		"unknown generation":          "UPDATE campaigns SET generation_id = uuidv7() WHERE id = $1",
		"cancel reason while sending": "UPDATE campaign_channels SET cancel_reason = 'user' WHERE campaign_id = $1",
		"cancelled without a reason":  "UPDATE campaign_channels SET status = 'cancelling' WHERE campaign_id = $1",
		"retry without a time":        "INSERT INTO deliveries (campaign_id, customer_id, channel, status, reason) VALUES ($1, 1, 'sms', 'pending', 'retry')",
		"time without retry":          "INSERT INTO deliveries (campaign_id, customer_id, channel, status, next_attempt_at) VALUES ($1, 1, 'sms', 'pending', now())",
		"failed without a reason":     "INSERT INTO deliveries (campaign_id, customer_id, channel, status) VALUES ($1, 1, 'sms', 'failed')",
		"delivery of unknown channel": "INSERT INTO deliveries (campaign_id, customer_id, channel, status) VALUES ($1, 1, 'email', 'pending')",
		"sending without a batch":     "INSERT INTO deliveries (campaign_id, customer_id, channel, status) VALUES ($1, 1, 'sms', 'sending')",
	} {
		_, err := db.Exec(t.Context(), sql, campaign)
		if err == nil {
			t.Errorf("%s was accepted", name)
		}
		if errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	}
}
