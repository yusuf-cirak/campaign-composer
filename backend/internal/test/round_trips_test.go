package test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"smart-campaign-composer/internal/application/composer"
	"smart-campaign-composer/internal/application/delivery"
	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/infrastructure/postgres"
	"smart-campaign-composer/internal/infrastructure/provider"
	"smart-campaign-composer/internal/infrastructure/river"
	"smart-campaign-composer/internal/test/testkit"
)

// roundTrips counts what a pool sends to the database. A batch is one round trip.
type roundTrips struct{ n int }

func (r *roundTrips) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	r.n++
	return ctx
}
func (r *roundTrips) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func (r *roundTrips) TraceBatchStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceBatchStartData) context.Context {
	r.n++
	return ctx
}
func (r *roundTrips) TraceBatchQuery(context.Context, *pgx.Conn, pgx.TraceBatchQueryData) {}
func (r *roundTrips) TraceBatchEnd(context.Context, *pgx.Conn, pgx.TraceBatchEndData)     {}

// A query inside a loop over campaigns or people shows up here as a number that grows.
func TestStore_MoreCampaignsNeedNoMoreRoundTrips(t *testing.T) {
	t.Parallel()
	const many = 5
	one, five := measureRoundTrips(t, 1), measureRoundTrips(t, many)
	for flow, want := range one {
		if got := five[flow]; got != want || want == 0 {
			t.Errorf("%s: %d round trips for one campaign, %d for %d", flow, want, got, many)
		}
	}
}

func measureRoundTrips(t *testing.T, campaigns int) map[string]int {
	t.Helper()
	s := newStack(t, stackOptions{template: testkit.Seeded, noWorker: true})
	counter := &roundTrips{}
	config := s.db.Config()
	config.ConnConfig.Tracer = counter
	pool, err := pgxpool.NewWithConfig(t.Context(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	jobs, err := river.NewJobs(pool)
	if err != nil {
		t.Fatal(err)
	}
	store := postgres.New(pool, jobs)
	spent := map[string]int{}
	run := func(flow string, step func(context.Context) error) {
		t.Helper()
		counter.n = 0
		if err := step(t.Context()); err != nil {
			t.Fatalf("%s: %v", flow, err)
		}
		spent[flow] = counter.n
	}

	// The same two people in every campaign: one has an unknown number, the other gets the message.
	for range campaigns {
		s.addCampaign(people{domain.SMS: 2})
	}
	testkit.Exec(t, s.db, `UPDATE deliveries d SET status = 'provider_sent', attempts = 1, provider_sent_at = now(),
		next_check_at = now() + interval '5 minutes', batch_id = b.id
		FROM (SELECT id AS campaign_id, uuidv7() AS id FROM campaigns) b WHERE b.campaign_id = d.campaign_id`)
	testkit.Exec(t, s.db, "UPDATE campaign_stats SET status = 'provider_sent'")
	testkit.Exec(t, s.db, `INSERT INTO webhook_events (event_id, delivery_id, batch_id, status, error_code, occurred_at)
		SELECT id::text, id, batch_id, CASE WHEN is_first THEN 'undelivered' ELSE 'delivered' END, CASE WHEN is_first THEN '30005' END, now()
		FROM (SELECT *, customer_id = min(customer_id) OVER () AS is_first FROM deliveries) d`)
	run("results", delivery.NewResults(store, nil, provider.Codes{}, testRetryWaits, s.log).ProcessWebhookEvents)
	if n := testkit.Query[int](t, s.db, "SELECT count(*) FROM campaigns WHERE status = 'completed'"); n != campaigns {
		t.Errorf("%d of %d campaigns completed", n, campaigns)
	}
	// 30005 needs a second campaign, and here it comes in the same transaction as the first.
	if n := testkit.Query[int](t, s.db, "SELECT count(*) FROM address_blocks WHERE blocked_at IS NOT NULL"); n != campaigns-1 {
		t.Errorf("%d campaigns closed %d addresses", campaigns, n)
	}

	for range campaigns {
		testkit.Exec(t, s.db, "UPDATE campaigns SET status = 'queued', expanded_at = NULL WHERE id = $1", s.addCampaign(nil))
	}
	run("abandoned preparations", delivery.NewPreparer(store, s.log).FailAbandoned)
	if n := testkit.Query[int](t, s.db, "SELECT count(*) FROM campaigns WHERE failure_code = 'expansion_failed'"); n != campaigns {
		t.Errorf("%d of %d preparations failed", n, campaigns)
	}

	for range campaigns {
		testkit.Exec(t, s.db, `WITH g AS (INSERT INTO ai_calls (id, campaign_id, kind) VALUES (uuidv7(), $1, 'rule') RETURNING id)
			UPDATE campaigns SET status = 'generating', launched_at = NULL, expanded_at = NULL, generation_id = g.id FROM g
			WHERE campaigns.id = $1`, s.addCampaign(nil))
	}
	run("orphaned generations", composer.NewGenerator(store, nil, nil, 0, s.log).ReleaseOrphans)
	if n := testkit.Query[int](t, s.db, `SELECT count(*) FROM ai_calls g JOIN campaigns c ON c.id = g.campaign_id
		WHERE g.error = 'interrupted' AND c.generation_id IS NULL`); n != campaigns {
		t.Errorf("%d of %d generations released", n, campaigns)
	}
	return spent
}
