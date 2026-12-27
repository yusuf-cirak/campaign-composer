package test

import (
	"encoding/json/v2"
	"math"
	"testing"
	"time"

	"smart-campaign-composer/internal/application/delivery"
	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/infrastructure/river"
	"smart-campaign-composer/internal/test/testkit"
)

func TestSend_ConsentClosedAfterThePreparationStopsOneChannel(t *testing.T) {
	t.Parallel()
	s, v, draft := draftStack(t)
	s.pause(domain.Channels[:]...)
	stop := s.work()
	v.mustLaunch(draft)
	v.reaches(draft.ID, "sending")
	stop()
	both := testkit.Query[[]int64](t, s.db, `SELECT array_agg(customer_id) FROM (SELECT customer_id FROM deliveries GROUP BY 1 HAVING count(*) = 2 ORDER BY 1 LIMIT 4) d`)
	// One consent closes, one closes while its retry waits, and one person has bought in the meantime.
	testkit.Exec(t, s.db, "UPDATE customer_consents SET allowed = false, updated_at = now() WHERE customer_id = ANY($1) AND channel = 'sms'", both[:2])
	testkit.Exec(t, s.db, "UPDATE deliveries SET reason = 'retry', attempts = 1, next_attempt_at = now() WHERE customer_id = $1 AND channel = 'sms'", both[1])
	testkit.Exec(t, s.db, "UPDATE campaign_stats SET count = count - 1 WHERE channel = 'sms' AND status = 'pending'")
	testkit.Exec(t, s.db, "INSERT INTO campaign_stats (campaign_id, channel, status, reason, count) VALUES ($1, 'sms', 'pending', 'retry', 1)", draft.ID)
	testkit.Exec(t, s.db, `INSERT INTO customer_behaviors (id, customer_id, behavior_type, occurred_at, properties)
		SELECT max(id) + 1, $1, 'purchase', now(), '{"category": "giyim", "brand": "Mavi", "price": 100}' FROM customer_behaviors`, both[2])
	testkit.Exec(t, s.db, "UPDATE channel_state SET paused_until = NULL, pause_reason = NULL")
	s.work()
	testkit.Eventually(t, testWait, "everybody to be served", func() bool {
		return testkit.Query[int](t, s.db, "SELECT count(*) FROM deliveries WHERE status IN ('pending', 'sending')") == 0
	})
	accepted := map[string]bool{}
	for _, m := range s.provider.messages() {
		accepted[m.Tags["delivery_id"]] = true
	}
	for i, want := range []struct{ sms, email string }{
		{"skipped consent_revoked", "provider_sent "},
		{"skipped consent_revoked", "provider_sent "},
		{"skipped rule_mismatch", "skipped rule_mismatch"},
		{"provider_sent ", "provider_sent "},
	} {
		for channel, status := range map[domain.Channel]string{domain.SMS: want.sms, domain.Email: want.email} {
			const who = " FROM deliveries WHERE customer_id = $1 AND channel = $2"
			got := testkit.Query[string](t, s.db, "SELECT status || ' ' || reason"+who, both[i], channel)
			id := testkit.Query[string](t, s.db, "SELECT id::text"+who, both[i], channel)
			if got != status || accepted[id] != (status == "provider_sent ") {
				t.Errorf("person %d by %s: %q, accepted %v, want %q", i, channel, got, accepted[id], status)
			}
		}
	}
	if n := testkit.Query[int](t, s.db, "SELECT count(*) FROM deliveries WHERE status = 'skipped'"); n != 4 {
		t.Errorf("%d people skipped, want 4", n)
	}
}

func allowedConsents(t *testing.T, s *stack) float64 {
	t.Helper()
	return testkit.Query[float64](t, s.db, "SELECT count(*) FROM customer_consents WHERE allowed")
}

func TestToggler_OneCopyWorksAndARestartStillReverts(t *testing.T) {
	t.Parallel()
	s := sendStack(t)
	s.options.isToggling = true
	before := testkit.Query[string](t, s.db, "SELECT md5(string_agg(customer_id || channel || allowed, ',' ORDER BY customer_id, channel)) FROM customer_consents")
	begin := time.Now()
	stops := []func(){s.work(), s.work(), s.work()}
	rounds := func() int {
		return testkit.Query[int](t, s.db, "SELECT count(*) FROM river.river_job WHERE kind = 'consent.revert'")
	}
	testkit.Eventually(t, testWait, "three rounds", func() bool { return rounds() >= 3 })
	for _, stop := range stops {
		stop()
	}
	const every, atStart = 5 * time.Second, 1
	if n, most := rounds(), int(time.Since(begin)/every)+atStart; n > most {
		t.Errorf("%d rounds in %v, want at most %d", n, time.Since(begin), most)
	}
	if n := testkit.Query[int](t, s.db, "SELECT count(*) FROM customer_consents WHERE updated_at > $1", begin); n != 10*rounds() {
		t.Errorf("%d consents changed in %d rounds", n, rounds())
	}
	if !testkit.Query[bool](t, s.db, "SELECT bool_and(scheduled_at BETWEEN now() + interval '1 minute' AND now() + interval '2 minutes') FROM river.river_job WHERE kind = 'consent.revert'") {
		t.Error("the way back is not two minutes away")
	}
	done := rounds()
	testkit.Exec(t, s.db, "UPDATE river.river_job SET scheduled_at = now(), state = 'available' WHERE kind = 'consent.revert'")
	s.options.isToggling = false // switched off, the old changes are still undone
	s.work()
	testkit.Eventually(t, testWait, "the consents to be as before", func() bool {
		return testkit.Query[string](t, s.db, "SELECT md5(string_agg(customer_id || channel || allowed, ',' ORDER BY customer_id, channel)) FROM customer_consents") == before
	})
	if rounds() != done {
		t.Error("the toggler works although it is off")
	}
}

func TestToggler_LaterWriteWins(t *testing.T) {
	t.Parallel()
	s := sendStack(t)
	store := s.store()
	if err := store.ToggleConsents(t.Context(), 200, time.Hour); err != nil {
		t.Fatal(err)
	}
	const closed = "SELECT count(*) FROM customer_consents WHERE NOT allowed AND customer_id = ANY($1) AND updated_at > now() - interval '1 minute'"
	stopped := testkit.Query[[]int64](t, s.db, "SELECT array_agg(customer_id) FROM (SELECT customer_id FROM customer_consents WHERE NOT allowed AND updated_at > now() - interval '1 minute' LIMIT 5) k")
	testkit.Exec(t, s.db, "UPDATE customer_consents SET updated_at = clock_timestamp() WHERE NOT allowed AND customer_id = ANY($1) AND updated_at > now() - interval '1 minute'", stopped) // STOP
	if err := store.RevertConsents(t.Context(), s.plannedReverts()[0].Changes); err != nil {
		t.Fatal(err)
	}
	if n := testkit.Query[int](t, s.db, closed, stopped); len(stopped) != 5 || n != 5 {
		t.Errorf("%d of %d stayed closed", n, len(stopped))
	}
}

func (s *stack) plannedReverts() []river.RevertConsentsArgs {
	s.Helper()
	raw := testkit.Query[[]string](s, s.db, "SELECT coalesce(array_agg(args::text ORDER BY id), '{}') FROM river.river_job WHERE kind = 'consent.revert' AND finalized_at IS NULL")
	plans := make([]river.RevertConsentsArgs, len(raw))
	for i, text := range raw {
		if err := json.Unmarshal([]byte(text), &plans[i]); err != nil {
			s.Fatal(err)
		}
	}
	return plans
}

// An hour is 720 rounds. Every change goes back 24 rounds, or two minutes, later.
func TestToggler_AnHourKeepsTheShareOfConsents(t *testing.T) {
	t.Parallel()
	s := sendStack(t)
	toggler := delivery.NewToggler(s.store())
	const rounds, back = 720, 24
	before := allowedConsents(t, s)
	most := 0.0
	for range rounds {
		if err := toggler.Toggle(t.Context()); err != nil {
			t.Fatal(err)
		}
		if plans := s.plannedReverts(); len(plans) > back {
			if err := toggler.Revert(t.Context(), plans[0].Changes); err != nil {
				t.Fatal(err)
			}
			testkit.Exec(t, s.db, "DELETE FROM river.river_job WHERE id = (SELECT min(id) FROM river.river_job WHERE kind = 'consent.revert')")
		}
		most = max(most, math.Abs(allowedConsents(t, s)-before)/before)
	}
	t.Logf("the share moved by %.2f%% at most", most*100)
	if most > 0.03 {
		t.Errorf("the share of consents moved by %.1f%%", most*100)
	}
}
