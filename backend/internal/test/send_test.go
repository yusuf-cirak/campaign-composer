package test

import (
	"context"
	"html"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"smart-campaign-composer/internal/application/composer"
	"smart-campaign-composer/internal/application/delivery"
	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/infrastructure/river"
	"smart-campaign-composer/internal/test/testkit"
)

func sendStack(t *testing.T, without ...string) *stack {
	t.Helper()
	return newStack(t, stackOptions{template: testkit.Seeded, noWorker: true, without: without})
}

// noTimer keeps the safety net from hiding a chain that broke.
var noTimer = river.WakeArgs{}.Kind()

type people = map[domain.Channel]int

// campaignOf tells which campaign every delivery belongs to.
func (s *stack) campaignOf() map[string]string {
	s.Helper()
	rows, err := s.db.Query(s.Context(), "SELECT id::text, campaign_id::text FROM deliveries")
	if err != nil {
		s.Fatal(err)
	}
	owners := map[string]string{}
	var id, campaign string
	if _, err := pgx.ForEachRow(rows, []any{&id, &campaign}, func() error { owners[id] = campaign; return nil }); err != nil {
		s.Fatal(err)
	}
	return owners
}

// checkLimit returns the accepted requests. The provider refuses whatever exceeds 100 a second. A delay on
// the way may push a request into the second of the one before (D20), so a few refusals are fine. A
// limiter that does not work gets one about every second time.
func checkLimit(t *testing.T, posts []post) (accepted []post) {
	t.Helper()
	for i, p := range posts {
		switch p.status {
		case http.StatusAccepted:
			accepted = append(accepted, p)
		case http.StatusTooManyRequests:
		default:
			t.Errorf("request %d got %d", i, p.status)
		}
	}
	refused := len(posts) - len(accepted)
	t.Logf("%d of %d requests were over the limit", refused, len(posts))
	if refused*4 > len(posts) {
		t.Errorf("%d of %d requests were over the limit", refused, len(posts))
	}
	return accepted
}

func TestSend_FiveThousandPeopleAndFiveWorkers(t *testing.T) {
	t.Parallel()
	s := sendStack(t)
	for range 5 {
		s.work()
	}
	big := s.sending(people{domain.Email: 5000})
	s.provider.waitForRequests(5)
	begin := time.Now()
	small := s.sending(people{domain.Email: 50})
	testkit.Eventually(t, testWait, "the small campaign to be sent", func() bool {
		return testkit.Query[int](t, s.db, "SELECT count(*) FROM deliveries WHERE campaign_id = $1 AND status = 'provider_sent'", small) == 50
	})
	t.Logf("50 people served after %v", time.Since(begin))
	if testkit.Query[int](t, s.db, "SELECT count(*) FROM deliveries WHERE campaign_id = $1 AND status = 'pending'", big) == 0 {
		t.Error("the small campaign waited for the big one")
	}
	testkit.Eventually(t, 2*testWait, "5,000 emails to be accepted", func() bool {
		s.checkCounters()
		if n := testkit.Query[int](t, s.db, `SELECT coalesce(max(n), 0) FROM (SELECT count(*) AS n FROM river.river_job
			WHERE kind = 'delivery.send' AND finalized_at IS NULL GROUP BY args) j`); n > 1 {
			t.Errorf("%d send jobs at once", n)
		}
		return testkit.Query[string](t, s.db, "SELECT status FROM campaigns WHERE id = $1", big) == "completed"
	})
	s.waitForStatus(big, domain.ProviderSent)

	accepted, owners := checkLimit(t, s.provider.requests()), s.campaignOf()
	seen, times := map[string]int{}, map[string]int{}
	for i, p := range accepted {
		inRequest := map[string]bool{}
		for _, id := range p.to {
			seen[owners[id]]++
			times[id]++
			inRequest[owners[id]] = true
		}
		if len(inRequest) != 1 || len(p.batches) != 1 {
			t.Errorf("request %d mixes %d campaigns and %d batches", i, len(inRequest), len(p.batches))
		}
	}
	if len(owners) != 5050 || len(times) != 5050 || seen[big] != 5000 || seen[small] != 50 {
		t.Errorf("the provider accepted %v, %d different people, for %d deliveries", seen, len(times), len(owners))
	}
}

func TestSend_TwentyCampaignsLaunchedAtOnce(t *testing.T) {
	t.Parallel()
	const campaigns = 20
	s := sendStack(t)
	// A few people a campaign: every one of them then needs a single turn on each channel.
	testkit.Exec(t, s.db, "UPDATE customer_consents SET allowed = false WHERE customer_id % 20 <> 0")
	for _, channel := range domain.Channels {
		s.provider.scenario(channel, fields{}) // results come back, because sms ends only with them
	}
	for range 3 {
		s.work()
	}
	var wg sync.WaitGroup
	visitors, drafts := make([]*visitor, campaigns), make([]state, campaigns)
	for i := range campaigns {
		visitors[i] = s.visitor()
		wg.Go(func() { drafts[i] = visitors[i].create(composer.Examples[0].Prompt) })
	}
	wg.Wait()
	replies := make([]reply, campaigns)
	for i := range campaigns {
		wg.Go(func() { replies[i] = visitors[i].launch(drafts[i]) })
	}
	wg.Wait()
	for i, r := range replies {
		if r.status != http.StatusOK {
			t.Fatalf("launch %d got %d: %s", i, r.status, r.body)
		}
	}
	testkit.Eventually(t, 2*testWait, "all campaigns to end", func() bool {
		s.checkCounters()
		return testkit.Query[int](t, s.db, "SELECT count(*) FROM campaigns WHERE status = 'completed'") == campaigns
	})

	owners, times := s.campaignOf(), map[string]int{}
	for _, channel := range domain.Channels {
		people, turns := map[string]int64{}, map[string]int{}
		for i, p := range checkLimit(t, s.requestsOf(channel)) {
			inRequest := map[string]bool{}
			for _, id := range p.to {
				people[owners[id]]++
				times[id]++
				inRequest[owners[id]] = true
			}
			if len(inRequest) != 1 {
				t.Errorf("%s request %d mixes %d campaigns", channel, i, len(inRequest))
			}
			turns[owners[p.to[0]]]++
		}
		for _, d := range drafts {
			if want := d.recipients(channel); want == 0 || people[d.ID] != want || turns[d.ID] != 1 {
				t.Errorf("%s: %d people in %d turns, the draft counted %d", channel, people[d.ID], turns[d.ID], want)
			}
		}
	}
	for id, n := range times {
		if n != 1 {
			t.Errorf("delivery %s was accepted %d times", id, n)
		}
	}
	if len(times) != len(owners) {
		t.Errorf("%d of %d people were served", len(times), len(owners))
	}
	testkit.Eventually(t, testWait, "every result", func() bool { return s.count("status <> 'delivered'") == 0 })
	s.checkCounters()
}

func TestSend_LaunchedCampaignReachesEverybodyCounted(t *testing.T) {
	t.Parallel()
	s, v, draft := draftStack(t)
	s.work()
	v.mustLaunch(draft)
	s.waitForStatus(draft.ID, domain.ProviderSent) // so nobody was skipped
	got := map[domain.Channel]int64{}
	for _, m := range s.provider.messages() {
		got[m.Channel]++
		if m.Channel == domain.SMS && !strings.HasSuffix(m.Text, domain.SMSOptOut) || m.Channel == domain.Email && !strings.Contains(m.Text, domain.EmailOptOut) {
			t.Fatalf("no way to opt out: %s", m.Text)
		}
	}
	for _, channel := range domain.Channels {
		if got[channel] != draft.recipients(channel) || got[channel] == 0 {
			t.Errorf("%s: %d messages, the draft counted %d", channel, got[channel], draft.recipients(channel))
		}
	}
	for _, p := range s.provider.requests() {
		if len(p.batches) != 1 {
			t.Errorf("%d batches in a request", len(p.batches))
		}
	}
}

func TestSend_LastCheckSkipsWhoeverChanged(t *testing.T) {
	t.Parallel()
	s := sendStack(t)
	id := s.addCampaign(people{domain.Email: 5})
	customers := testkit.Query[[]int64](t, s.db, "SELECT array_agg(customer_id ORDER BY customer_id) FROM deliveries")
	testkit.Exec(t, s.db, `UPDATE campaigns SET rule = '{"all": [{"any": [{"kind": "profile", "field": "city", "op": "neq", "value": "Gone"}]}]}'`)
	testkit.Exec(t, s.db, "UPDATE customer_consents SET allowed = false, updated_at = now() WHERE channel = 'email' AND customer_id = $1", customers[0])
	testkit.Exec(t, s.db, "DELETE FROM customer_consents WHERE channel = 'email' AND customer_id = $1", customers[1])
	testkit.Exec(t, s.db, "UPDATE customers SET city = 'Gone' WHERE id = $1", customers[2])
	testkit.Exec(t, s.db, `INSERT INTO address_blocks (customer_id, channel, address_hash, reason, provider_code, campaign_id, blocked_at)
		SELECT id, 'email', sha256(convert_to(email, 'UTF8')), 'mailbox_not_found', '5.1.1', $1, now() FROM customers WHERE id = $2`, id, customers[3])
	s.work()
	testkit.Eventually(t, testWait, "the campaign to end", func() bool {
		return testkit.Query[string](t, s.db, "SELECT status FROM campaigns") == "completed"
	})
	got := testkit.Query[[]string](t, s.db, "SELECT array_agg(status || ' ' || reason ORDER BY customer_id) FROM deliveries")
	want := []string{"skipped consent_revoked", "skipped consent_revoked", "skipped rule_mismatch", "skipped address_blocked", "provider_sent "}
	if !slices.Equal(got, want) || len(s.provider.messages()) != 1 {
		t.Errorf("%d messages, %q", len(s.provider.messages()), got)
	}
}

func TestSend_NamesArePlainText(t *testing.T) {
	t.Parallel()
	s := sendStack(t)
	s.addCampaign(people{domain.Email: 3})
	names := []string{`<a href="https://kotu.example">tıkla</a>`, "{{last_name}}", " "}
	for i, name := range names {
		testkit.Exec(t, s.db, "UPDATE customers SET first_name = $1, last_name = 'Soyad' WHERE id = (SELECT customer_id FROM deliveries ORDER BY customer_id OFFSET $2 LIMIT 1)", name, i)
	}
	s.work()
	s.provider.waitForRequests(1)
	testkit.Eventually(t, testWait, "three messages", func() bool { return len(s.provider.messages()) == 3 })
	var all strings.Builder
	for _, m := range s.provider.messages() {
		all.WriteString(m.Text)
	}
	for _, name := range []string{names[0], names[1], "Değerli Müşterimiz"} {
		if !strings.Contains(html.UnescapeString(all.String()), "Merhaba "+name+"</h1>") {
			t.Errorf("%q is not shown", name)
		}
	}
	for _, active := range []string{"kotu.example\">", "{{", "Soyad"} {
		if strings.Contains(all.String(), active) {
			t.Errorf("%q became part of the page", active)
		}
	}
}

func TestSend_UnresolvedVariableNeverLeaves(t *testing.T) {
	t.Parallel()
	s := sendStack(t)
	id := s.addCampaign(people{domain.SMS: 3, domain.Email: 3})
	testkit.Exec(t, s.db, `UPDATE campaigns SET sms_text = 'Merhaba {{first_name}}', email_content = jsonb_set(email_content, '{heading}', '"{{coupon}}"')`)
	s.work()
	s.waitForStatus(id, domain.Failed)
	if n := testkit.Query[int](t, s.db, "SELECT count(*) FROM deliveries WHERE reason = 'unresolved_variable'"); n != 6 {
		t.Errorf("%d rows name the reason", n)
	}
	if n := len(s.provider.requests()); n != 0 {
		t.Errorf("%d requests", n)
	}
}

// missedTurns counts the turns a worker gave up because it was late. A busy computer adds some.
func (s *stack) missedTurns() int { return strings.Count(s.logged.String(), `"outcome":"not_sent"`) }

// refusedTurns is not zero when the clock of the computer jumped: two turns then come too close together.
func (s *stack) refusedTurns() int {
	return strings.Count(s.logged.String(), `"outcome":"rate_limited"`)
}

func TestSend_LateWorkerGivesItsTurnUp(t *testing.T) {
	t.Parallel()
	s := sendStack(t)
	id := s.addCampaign(people{domain.SMS: 30})
	release := s.hold("SELECT 1 FROM campaign_channels FOR UPDATE")
	s.work()
	s.waitForBlocked()
	testkit.Eventually(t, testWait, "the worker to be too late", func() bool {
		return testkit.Query[bool](t, s.db, "SELECT clock_timestamp() > next_send_at - interval '0.9 seconds' FROM channel_state WHERE channel = 'sms'")
	})
	release()
	s.waitForStatus(id, domain.ProviderSent)
	if n := len(s.provider.requests()); n != 1 {
		t.Errorf("%d requests, want only the one in its own turn", n)
	}
	missed := s.missedTurns()
	if missed == 0 {
		t.Error("the late turn is not logged")
	}
	if n := testkit.Query[int](t, s.db, "SELECT turn_no FROM channel_state WHERE channel = 'sms'"); n != missed+1 {
		t.Errorf("%d turns, want %d", n, missed+1)
	}
}

func TestSend_CancelBeforeTheLastCheckSendsNothing(t *testing.T) {
	t.Parallel()
	s := sendStack(t, noTimer)
	s.sending(people{domain.Email: 30})
	cancel, err := s.db.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cancel.Rollback(context.Background()) }()
	if _, err := cancel.Exec(t.Context(), "UPDATE campaign_channels SET status = 'cancelling', cancel_reason = 'user'"); err != nil {
		t.Fatal(err)
	}
	s.work()
	s.waitForBlocked()
	if err := cancel.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	s.waitForChainEnd(domain.Email)
	if n := len(s.provider.requests()); n != 0 {
		t.Errorf("%d requests after the cancellation", n)
	}
	if n := testkit.Query[int](t, s.db, "SELECT count(*) FROM deliveries WHERE status = 'pending'"); n != 30 {
		t.Errorf("%d people left for the cancel job, want 30", n)
	}
}

func (s *stack) unfinishedJobs(channel domain.Channel) int {
	s.Helper()
	return testkit.Query[int](s, s.db, "SELECT count(*) FROM river.river_job WHERE kind = 'delivery.send' AND finalized_at IS NULL AND args->>'channel' = $1", channel)
}

func (s *stack) waitForChainEnd(channel domain.Channel) {
	s.Helper()
	testkit.Eventually(s, testWait, "the chain to end", func() bool { return s.unfinishedJobs(channel) == 0 })
}

func TestSend_SecondDeliveryForAPersonIsImpossible(t *testing.T) {
	t.Parallel()
	s := sendStack(t)
	s.sending(people{domain.SMS: 1})
	_, err := s.db.Exec(t.Context(), "INSERT INTO deliveries (campaign_id, customer_id, channel, status) SELECT campaign_id, customer_id, channel, 'pending' FROM deliveries")
	if err == nil || !strings.Contains(err.Error(), "23505") {
		t.Errorf("a second row for the same person: %v", err)
	}
}

func TestSend_FrozenRunWritesOnlyItsOwnBatch(t *testing.T) {
	t.Parallel()
	s := sendStack(t, noTimer)
	s.options.messagesPerPerson = 2 // for the person whose newer batch is invented below
	next := s.provider.hold()
	s.work()
	s.work()
	id := s.sending(people{domain.Email: 250})
	frozen := s.provider.waitForRequests(1)[0]
	// The rescue: the job goes back to the queue and the other worker takes it.
	testkit.Exec(t, s.db, "UPDATE river.river_job SET state = 'available', scheduled_at = now() WHERE kind = 'delivery.send' AND state = 'running'")
	replacement := s.provider.waitForRequests(2)[1]
	chain := func() string {
		return testkit.Query[string](t, s.db, "SELECT coalesce(string_agg(concat(id, ' attempt ', attempt), ', '), 'none') FROM river.river_job WHERE kind = 'delivery.send' AND state = 'running'")
	}
	owned := chain()
	// A webhook brought one result and one person is on the way with a newer batch.
	testkit.Exec(t, s.db, "UPDATE deliveries SET status = 'delivered', next_check_at = NULL WHERE id = $1", frozen.to[0])
	testkit.Exec(t, s.db, "UPDATE deliveries SET batch_id = uuidv7(), status = 'sending', next_check_at = NULL WHERE id = $1", frozen.to[1])
	testkit.Exec(t, s.db, "UPDATE campaign_stats SET count = count - 2 WHERE status = 'unknown'")
	testkit.Exec(t, s.db, "UPDATE campaign_stats SET count = count + 1 WHERE status = 'sending'")
	testkit.Exec(t, s.db, "INSERT INTO campaign_stats (campaign_id, channel, status, count) VALUES ($1, 'email', 'delivered', 1)", id)
	next() // either of the two; the frozen one is first in line for its own timeout
	accepted := func() int {
		return testkit.Query[int](t, s.db, "SELECT count(*) FROM deliveries WHERE batch_id = (SELECT batch_id FROM deliveries WHERE id = $1) AND status = 'provider_sent'", frozen.to[2])
	}
	testkit.Eventually(t, testWait, "the frozen run to save its batch", func() bool { return accepted() == 98 })
	// Longer than River takes to book a result, but not longer than the replacement waits for its answer.
	until := time.Now().Add(time.Second)
	if latest := replacement.at.Add(9 * time.Second); latest.Before(until) {
		until = latest
	}
	for ; time.Now().Before(until); time.Sleep(20 * time.Millisecond) {
		if now := chain(); now != owned || s.unfinishedJobs(domain.Email) != 1 {
			t.Fatalf("the frozen run touched the chain of its replacement: %s, before %s", now, owned)
		}
	}
	for i, want := range []string{"delivered", "sending"} {
		if got := testkit.Query[string](t, s.db, "SELECT status FROM deliveries WHERE id = $1", frozen.to[i]); got != want {
			t.Errorf("person %d is %s, want %s", i, got, want)
		}
	}
	s.checkCounters()
	s.provider.open()
	s.waitForChainEnd(domain.Email)
	if n := testkit.Query[int](t, s.db, "SELECT count(*) FROM deliveries WHERE status = 'provider_sent'"); n != 249 {
		t.Errorf("%d people accepted, want 249", n)
	}
}

// addAndWake adds a campaign the way the preparation does, in a transaction the caller ends.
func (s *stack) addAndWake(tx pgx.Tx, id string) error {
	jobs, err := river.NewJobs(s.db.Pool)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(s.Context(), "UPDATE campaign_channels SET status = 'sending', finished_at = NULL WHERE campaign_id = $1", id); err != nil {
		return err
	}
	_, err = jobs.Wake(s.Context(), tx, river.SendArgs{Channel: domain.Email})
	return err
}

func TestSend_PersonAddedBeforeTheChainLooks(t *testing.T) {
	t.Parallel()
	s := sendStack(t, noTimer)
	next := s.provider.hold()
	s.work()
	first := s.sending(people{domain.Email: 1})
	s.provider.waitForRequests(1)
	second := s.addCampaign(people{domain.Email: 1})
	testkit.Exec(t, s.db, "UPDATE campaign_channels SET status = 'completed', finished_at = now() WHERE campaign_id = $1", second) // not there yet
	tx, err := s.db.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if err := s.addAndWake(tx, second); err != nil {
		t.Fatal(err)
	}
	next()
	s.waitForBlocked() // the chain wants to complete the job that the new campaign has just touched
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	s.provider.open()
	s.waitForStatus(first, domain.ProviderSent)
	s.waitForStatus(second, domain.ProviderSent)
}

func TestSend_PersonAddedAfterTheChainLooked(t *testing.T) {
	t.Parallel()
	s := sendStack(t, noTimer)
	first := s.addCampaign(people{domain.Email: 1})
	second := s.addCampaign(people{domain.Email: 1})
	testkit.Exec(t, s.db, "UPDATE campaign_channels SET status = 'completed', finished_at = now() WHERE campaign_id = $1", second) // not there yet
	// The deferred trigger stops the chain at its commit, after it looked and found nobody.
	testkit.Exec(t, s.db, "CREATE FUNCTION stop_here() RETURNS trigger LANGUAGE plpgsql AS 'BEGIN PERFORM pg_advisory_xact_lock(1); RETURN NULL; END'")
	testkit.Exec(t, s.db, `CREATE CONSTRAINT TRIGGER stop_here AFTER UPDATE ON river.river_job DEFERRABLE INITIALLY DEFERRED
		FOR EACH ROW WHEN (NEW.kind = 'delivery.send' AND NEW.state = 'completed') EXECUTE FUNCTION stop_here()`)
	release := s.hold("SELECT pg_advisory_xact_lock(1)")
	if _, err := s.store().WakeChannel(t.Context(), domain.Email); err != nil {
		t.Fatal(err)
	}
	s.work()
	s.waitForBlocked()
	tx, err := s.db.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	added := make(chan error, 1)
	go func() { added <- s.addAndWake(tx, second) }()
	s.waitForBlockedSessions(2)
	release()
	if err := <-added; err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	s.waitForStatus(first, domain.ProviderSent)
	s.waitForStatus(second, domain.ProviderSent)
}

func TestSend_LaunchAtTheEndOfAChainStartsAtOnce(t *testing.T) {
	t.Parallel()
	s, v, draft := draftStack(t)
	s.options.without = []string{noTimer}
	next := s.provider.hold()
	s.sending(people{domain.Email: 1})
	s.work()
	s.provider.waitForRequests(1)
	v.mustLaunch(draft)
	next()
	s.provider.open()
	v.reaches(draft.ID, "sending")
	testkit.Eventually(t, testWait, "the first message", func() bool {
		return testkit.Query[bool](t, s.db, "SELECT EXISTS (SELECT 1 FROM deliveries WHERE campaign_id = $1 AND channel = 'email' AND status = 'provider_sent')", draft.ID)
	})
}

func TestSend_NewCampaignDoesNotWaitForALaterRetry(t *testing.T) {
	t.Parallel()
	s, v, draft := draftStack(t)
	s.options.without = []string{noTimer}
	waiting := s.addCampaign(people{domain.Email: 1})
	testkit.Exec(t, s.db, "UPDATE deliveries SET reason = 'retry', attempts = 1, next_attempt_at = now() + interval '15 minutes' WHERE campaign_id = $1", waiting)
	testkit.Exec(t, s.db, "UPDATE campaign_stats SET reason = 'retry' WHERE campaign_id = $1", waiting)
	s.work()
	if _, err := s.store().WakeChannel(t.Context(), domain.Email); err != nil {
		t.Fatal(err)
	}
	if !testkit.Query[bool](t, s.db, "SELECT bool_and(state = 'scheduled' AND scheduled_at > now() + interval '14 minutes') FROM river.river_job WHERE kind = 'delivery.send'") {
		t.Fatal("the next turn is not planned for the retry")
	}
	v.mustLaunch(draft)
	v.reaches(draft.ID, "sending")
	testkit.Eventually(t, testWait, "the first message", func() bool {
		return testkit.Query[bool](t, s.db, "SELECT EXISTS (SELECT 1 FROM deliveries WHERE campaign_id = $1 AND channel = 'email' AND status = 'provider_sent')", draft.ID)
	})
}

func TestSend_PausedSMSDoesNotStopEmail(t *testing.T) {
	t.Parallel()
	s := sendStack(t, noTimer)
	id := s.addCampaign(people{domain.SMS: 200, domain.Email: 200})
	until := testkit.Query[time.Time](t, s.db, "UPDATE channel_state SET pause_reason = 'unavailable', paused_until = now() + interval '30 seconds' WHERE channel = 'sms' RETURNING paused_until")
	s.wake()
	s.work()
	s.waitForStatus(id, domain.ProviderSent)
	last := map[domain.Channel]time.Time{}
	for _, p := range s.provider.requests() {
		last[p.channel] = p.at
		if p.channel == domain.SMS && p.at.Before(until.Add(-50*time.Millisecond)) { // two clocks
			t.Errorf("an sms left %v before the pause ended", until.Sub(p.at))
		}
	}
	if !last[domain.Email].Before(until) {
		t.Errorf("email ended %v after the sms pause", last[domain.Email].Sub(until))
	}
}

func TestSend_BigCampaignsTakeTurns(t *testing.T) {
	t.Parallel()
	s := sendStack(t)
	s.addCampaign(people{domain.Email: 400})
	s.addCampaign(people{domain.Email: 400})
	s.work()
	testkit.Eventually(t, testWait, "both campaigns to end", func() bool {
		return testkit.Query[bool](t, s.db, "SELECT bool_and(status = 'completed') FROM campaigns")
	})
	owners := s.campaignOf()
	last, repeated := "", 0
	for _, p := range s.provider.requests() {
		if owners[p.to[0]] == last {
			repeated++
		}
		last = owners[p.to[0]]
	}
	// A lost turn repeats the other campaign at once, and the late one at the end, when it is alone.
	if missed := s.missedTurns() + s.refusedTurns(); repeated > 2*missed {
		t.Errorf("%d requests served the same campaign again, with %d lost turns", repeated, missed)
	}
}

// Counters stay right while results of two batches of one campaign are saved together.
func TestSend_LastTwoBatchesCloseTheCampaign(t *testing.T) {
	t.Parallel()
	s := sendStack(t)
	id := s.addCampaign(people{domain.Email: 100})
	batches := []domain.BatchID{domain.NewBatchID(), domain.NewBatchID()}
	for _, batch := range batches {
		testkit.Exec(t, s.db, "UPDATE deliveries SET status = 'sending', batch_id = $1 WHERE id IN (SELECT id FROM deliveries WHERE status = 'pending' LIMIT 50)", batch)
	}
	testkit.Exec(t, s.db, "UPDATE campaign_stats SET status = 'sending'")
	release := s.hold("SELECT 1 FROM campaign_channels FOR UPDATE")
	sender := delivery.NewSender(s.store(), nil, nil, nil, "", s.log)
	turn := delivery.Turn{Campaign: domain.CampaignState{ID: campaignID(t, id)}, Channel: domain.Email}
	var wg sync.WaitGroup
	for _, batch := range batches {
		wg.Go(func() {
			if _, err := sender.SaveTurn(t.Context(), delivery.Job{}, turn, batch, domain.Outcome{Kind: domain.Accepted}); err != nil {
				t.Error(err)
			}
		})
	}
	s.waitForBlockedSessions(2)
	release()
	wg.Wait()
	if got := testkit.Query[string](t, s.db, "SELECT c.status || ' ' || h.status FROM campaigns c JOIN campaign_channels h ON h.campaign_id = c.id"); got != "completed completed" {
		t.Errorf("campaign and channel are %s", got)
	}
}
