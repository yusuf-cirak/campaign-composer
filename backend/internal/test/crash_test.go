package test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.uber.org/zap"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/infrastructure/postgres"
	"smart-campaign-composer/internal/infrastructure/valkey"
	"smart-campaign-composer/internal/test/testkit"
)

// rescue does what River does a minute after a worker died.
func (s *stack) rescue() {
	s.Helper()
	testkit.Eventually(s, testWait, "the killed worker's session to end", func() bool {
		return testkit.Query[int](s, s.db, `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database()
			AND (state LIKE 'idle in transaction%' OR cardinality(pg_blocking_pids(pid)) > 0)`) == 0
	})
	testkit.Exec(s, s.db, "UPDATE river.river_job SET state = 'available', scheduled_at = now() WHERE state = 'running'")
}

func (s *stack) receipts() *valkey.Receipts {
	s.Helper()
	client, err := valkey.Open(testkit.ValkeyAddr(s), zap.NewNop())
	if err != nil {
		s.Fatal(err)
	}
	s.Cleanup(client.Close)
	return valkey.NewReceipts(client)
}

func batchOf(t testing.TB, p post) domain.BatchID {
	t.Helper()
	var id domain.BatchID
	for text := range p.batches {
		if err := id.UnmarshalText([]byte(text)); err != nil {
			t.Fatal(err)
		}
	}
	return id
}

func (s *stack) completes(id string) {
	s.Helper()
	testkit.Eventually(s, 2*testWait, "the campaign to complete", func() bool { return s.visitorStatus(id) == "completed" })
}

// A worker is killed at every step of a turn. Everybody gets exactly one message in the end; the common
// check of every test looks at that too.
func TestCrash_KilledSenderLosesNobody(t *testing.T) {
	t.Parallel()
	const size = 130
	for name, tt := range map[string]struct {
		// kill waits for the moment and ends the worker.
		kill    func(s *stack, kill func())
		asks    bool // the provider has to be asked
		script  fields
		isBlind bool // no receipt can be written
	}{
		"after choosing": {kill: func(s *stack, kill func()) {
			release := s.hold("SELECT 1 FROM campaign_channels FOR UPDATE")
			s.begin()
			s.waitForBlocked()
			kill()
			release()
		}},
		"after claiming": {asks: true, kill: func(s *stack, kill func()) {
			s.provider.hold()
			s.begin()
			s.provider.waitForRequests(1)
			kill()
			s.provider.open()
		}},
		"after the acceptance": {asks: true, script: fields{"webhooks": fields{"delay_ms": 8000}, "responses": []fields{{"status": 202, "no_reply": true}}}, kill: func(s *stack, kill func()) {
			s.begin()
			testkit.Eventually(s, testWait, "the acceptance", func() bool { return len(s.provider.messages()) == domain.TurnSize })
			kill()
		}},
		"while saving":                   {kill: killWhileSaving(true)},
		"while saving without a receipt": {asks: true, isBlind: true, kill: killWhileSaving(false)},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := sendStack(t)
			script := tt.script
			if script == nil {
				script = fields{}
			}
			s.provider.scenario(domain.SMS, script)
			s.pause(domain.SMS) // the timer must not start before the test is ready
			id := s.addCampaign(people{domain.SMS: size})
			cache := testkit.ValkeyAddr(t)
			if tt.isBlind {
				cache = "127.0.0.1:1"
			}
			process := startSelf(t, "worker", dbEnv+"="+s.db.URL, valkeyEnv+"="+cache, aiEnv+"=http://127.0.0.1:1", sendEnv+"="+s.provider.URL)
			testkit.Eventually(t, testWait, "the worker to run", func() bool {
				return testkit.Query[int](t, s.db, "SELECT count(*) FROM river.river_job WHERE kind = 'periodic.cleanup' AND state = 'completed'") > 0
			})
			tt.kill(s, func() { kill(process) })
			s.rescue()
			s.work()
			if tt.asks {
				testkit.Eventually(t, testWait, "the provider's word", func() bool {
					s.hurry()
					return s.provider.lookups() > 0 && s.count("status IN ('sending', 'unknown')") == 0
				})
			}
			s.completes(id)
			if n := s.count("status = 'delivered' AND attempts = 1"); n != size {
				t.Errorf("%d people reached", n)
			}
			if asked := s.provider.lookups(); (asked > 0) != tt.asks {
				t.Errorf("the provider was asked %d times", asked)
			}
			if got := len(s.provider.messages()); got != size {
				t.Errorf("%d messages for %d people", got, size)
			}
		})
	}
}

// wake starts the chain of every channel.
func (s *stack) wake() {
	s.Helper()
	for _, channel := range domain.Channels {
		if _, err := s.store().WakeChannel(s.Context(), channel); err != nil {
			s.Fatal(err)
		}
	}
}

// begin ends the pause of a test and starts the chains.
func (s *stack) begin() {
	s.Helper()
	testkit.Exec(s, s.db, "UPDATE channel_state SET paused_until = NULL, pause_reason = NULL")
	s.wake()
}

// killWhileSaving stops the worker between the provider's answer and its commit. The results come late, so
// nothing but a receipt or a question can tell what happened.
func killWhileSaving(hasReceipt bool) func(*stack, func()) {
	return func(s *stack, kill func()) {
		s.Helper()
		s.provider.scenario(domain.SMS, fields{"webhooks": fields{"delay_ms": 8000}})
		next := s.provider.hold()
		s.begin()
		batch := batchOf(s, s.provider.waitForRequests(1)[0])
		release := s.hold("LOCK TABLE campaign_stats IN SHARE MODE")
		next()
		s.waitForBlocked()
		if receipts := s.receipts(); hasReceipt {
			testkit.Eventually(s, testWait, "the receipt", func() bool {
				_, isFound, err := receipts.Find(s.Context(), batch)
				return err == nil && isFound
			})
		}
		if s.count("status = 'provider_sent'") != 0 {
			s.Fatal("the result is saved already")
		}
		kill()
		s.provider.open()
		release()
	}
}

func TestCrash_RestartedRunLeavesFinishedPeopleAlone(t *testing.T) {
	t.Parallel()
	s, _ := acceptedStack(t, people{domain.Email: 20})
	testkit.Exec(t, s.db, "UPDATE deliveries SET status = 'delivered', next_check_at = NULL WHERE id IN (SELECT id FROM deliveries ORDER BY id LIMIT 5)")
	testkit.Exec(t, s.db, "UPDATE campaign_stats SET count = 15 WHERE status = 'provider_sent'")
	testkit.Exec(t, s.db, "INSERT INTO campaign_stats (campaign_id, channel, status, count) SELECT campaign_id, channel, 'delivered', 5 FROM campaign_channels")
	testkit.Exec(t, s.db, "UPDATE river.river_job SET state = 'available', finalized_at = NULL, scheduled_at = now() WHERE id = (SELECT max(id) FROM river.river_job WHERE kind = 'delivery.send')")
	s.work()
	s.waitForChainEnd(domain.Email)
	if posts, asked := len(s.provider.requests()), s.provider.lookups(); posts != 1 || asked != 0 {
		t.Errorf("%d requests and %d questions", posts, asked)
	}
}

func TestCrash_ReceiptOfAnOlderAttemptIsNoProof(t *testing.T) {
	t.Parallel()
	s := sendStack(t)
	s.options.messagesPerPerson = 2
	s.provider.scenario(domain.SMS, fields{"webhooks": fields{"drop": true}, "responses": []fields{{"status": 202}, {"status": 500}}})
	stop := s.work()
	id := s.sending(people{domain.SMS: 5})
	s.waitForStatus(id, domain.ProviderSent)
	first := batchOf(t, s.provider.requests()[0])
	if _, isFound, err := s.receipts().Find(t.Context(), first); err != nil || !isFound {
		t.Fatalf("the first attempt left no receipt: %v", err)
	}
	stop()
	// The phone was off, and the second attempt gets no usable answer.
	testkit.Exec(t, s.db, "UPDATE deliveries SET status = 'pending', reason = 'retry', next_check_at = NULL, next_attempt_at = now()")
	testkit.Exec(t, s.db, "UPDATE campaign_stats SET status = 'pending', reason = 'retry' WHERE count > 0")
	s.wake()
	s.work()
	s.provider.waitForRequests(2)
	testkit.Eventually(t, testWait, "the second attempt to stay unclear", func() bool { return s.count("status = 'unknown' AND attempts = 1 AND batch_id <> $1", first) == 5 })
	testkit.Eventually(t, testWait, "a question to the provider", func() bool { return s.provider.lookups() > 0 })
}

func TestValkey_SendingDoesNotNeedIt(t *testing.T) {
	t.Parallel()
	for name, breaks := range map[string]bool{"stopped": false, "hanging": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := sendStack(t)
			proxy := testkit.NewProxy(t, testkit.ValkeyAddr(t))
			proxy.Open(t)
			s.options.cache = proxy.Addr
			stop := s.work()
			s.waitForStatus(s.sending(people{domain.SMS: 1}), domain.ProviderSent) // the connection works
			if breaks {
				defer proxy.Stall()()
			} else {
				proxy.Close()
			}
			before := len(s.provider.requests())
			id := s.sending(people{domain.SMS: 500})
			s.waitForStatus(id, domain.ProviderSent)
			posts, accepted := s.provider.requests()[before:], 0
			for _, p := range posts {
				if p.status == http.StatusAccepted {
					accepted++
				}
			}
			const longest = 7 * time.Second // four slots of 1.05 seconds, and two that a busy computer missed; missing every slot takes over 8
			// A jump of the clock may get a request refused. The pause after it says nothing about Valkey.
			wasPaused := accepted < len(posts)
			if took := posts[len(posts)-1].at.Sub(posts[0].at); accepted != 5 || took > longest && !wasPaused {
				t.Errorf("%d of %d requests were accepted in %v", accepted, len(posts), took)
			}
			if !strings.Contains(s.logged.String(), "receipt not written") {
				t.Error("the lost receipts are not logged")
			}
			stop()
		})
	}
}

func (s *stack) dbURL() *url.URL {
	s.Helper()
	parsed, err := url.Parse(s.db.URL)
	if err != nil {
		s.Fatal(err)
	}
	return parsed
}

// hurry makes the next question due. It locks the rows in the application's order, so the two never deadlock.
func (s *stack) hurry() {
	s.Helper()
	testkit.Exec(s, s.db, "UPDATE deliveries SET next_check_at = now() WHERE id IN (SELECT id FROM deliveries WHERE status = 'unknown' ORDER BY id FOR NO KEY UPDATE)")
	s.wake()
}

func TestUnclear_AcceptedWithoutAnAnswerIsFound(t *testing.T) {
	t.Parallel()
	s := sendStack(t)
	// Pages of 50, and the second page of the first question fails.
	s.provider.scenario(domain.SMS, fields{"webhooks": fields{"delay_ms": 3_600_000}, "responses": []fields{{"status": 202, "no_reply": true}},
		"queries": fields{"max_page_size": 50, "responses": []fields{{"status": 200}, {"status": 503}, {"status": 404}}}})
	s.work()
	id := s.sending(people{domain.SMS: 100})
	testkit.Eventually(t, testWait, "the request to end without an answer", func() bool { return s.count("status = 'unknown'") == 100 })
	if n := s.count("next_check_at > now() + interval '8 seconds'"); n != 100 {
		t.Errorf("%d people are asked about after ten seconds", n)
	}
	for _, questions := range []int{2, 3} {
		s.hurry()
		testkit.Eventually(t, testWait, "a failed question", func() bool { return s.provider.lookups() == questions })
		testkit.Eventually(t, testWait, "its note", func() bool {
			return s.count("status = 'unknown' AND not_found_answers = 0 AND next_check_at > now()") == 100
		})
	}
	s.hurry()
	s.waitForStatus(id, domain.ProviderSent)
	if n := len(s.provider.requests()); n != 1 || s.count("attempts = 1") != 100 {
		t.Errorf("%d requests", n)
	}
}

func TestUnclear_LostMessageGoesOutTwiceMoreAtMost(t *testing.T) {
	t.Parallel()
	s := sendStack(t)
	s.provider.scenario(domain.Email, fields{"responses": []fields{{"status": 500}, {"status": 502}, {"status": 504}}})
	before := counted(t, "scc_possible_duplicates", attribute.String("channel", "email"))
	s.work()
	id := s.sending(people{domain.Email: 7})
	for resends := range 3 {
		s.provider.waitForRequests(resends + 1)
		for asked := range 2 {
			testkit.Eventually(t, testWait, "the unclear answer", func() bool {
				return s.count("status = 'unknown' AND ambiguous_attempts = $1 AND not_found_answers = $2", resends, asked) == 7
			})
			if n := len(s.provider.requests()); n != resends+1 {
				t.Fatalf("%d requests after %d questions", n, asked)
			}
			s.hurry()
		}
	}
	s.completes(id)
	if n := s.count("status = 'failed' AND reason = 'unknown_outcome' AND attempts = 0"); n != 7 || len(s.provider.requests()) != 3 {
		t.Errorf("%d people failed after %d requests", n, len(s.provider.requests()))
	}
	if n := counted(t, "scc_possible_duplicates", attribute.String("channel", "email")) - before; n < 14 {
		t.Errorf("%d possible duplicates counted, want 14", n)
	}
}

func TestUnclear_ResultWhileWaitingIsEnough(t *testing.T) {
	t.Parallel()
	s := sendStack(t)
	s.provider.scenario(domain.SMS, fields{"webhooks": fields{"drop": true}, "responses": []fields{{"status": 500}}})
	s.work()
	id := s.sending(people{domain.SMS: 2})
	testkit.Eventually(t, testWait, "the unclear answer", func() bool { return s.count("status = 'unknown'") == 2 })
	rows := s.rows("true")
	s.webhook(domain.SMS, toJSON(t, []fields{resultEvent("a", rows[0], "delivered", ""), resultEvent("b", rows[1], "undelivered", "30006")}), time.Now())
	s.completes(id)
	s.waitForChainEnd(domain.SMS)
	if n := len(s.provider.requests()); n != 1 || s.count("status = 'delivered'") != 1 || s.count("reason = 'landline'") != 1 {
		t.Errorf("%d requests", n)
	}
}

func TestUnclear_AnHourWithoutAnAnswerEndsIt(t *testing.T) {
	t.Parallel()
	s := sendStack(t)
	s.provider.scenario(domain.Email, fields{"webhooks": fields{"drop": true}, "responses": []fields{{"status": 500}},
		"queries": fields{"responses": []fields{{"status": 503}, {"status": 503}, {"status": 503}, {"status": 503}}}})
	s.work()
	id := s.sending(people{domain.Email: 3})
	testkit.Eventually(t, testWait, "the unclear answer", func() bool { return s.count("status = 'unknown'") == 3 })
	s.hurry()
	testkit.Eventually(t, testWait, "the first question", func() bool { return s.provider.lookups() == 1 })
	if s.count("status = 'unknown'") != 3 {
		t.Fatal("a failed question decided something")
	}
	// The batch id carries its time: an hour ago.
	testkit.Exec(t, s.db, "UPDATE deliveries SET batch_id = uuidv7(interval '-61 minutes')")
	testkit.Exec(t, s.db, "UPDATE deliveries SET batch_id = (SELECT min(batch_id::text)::uuid FROM deliveries)")
	s.hurry()
	s.completes(id)
	if n := s.count("status = 'unconfirmed' AND reason = 'no_result'"); n != 3 || len(s.provider.requests()) != 1 {
		t.Fatalf("%d people given up after %d requests", n, len(s.provider.requests()))
	}
	s.webhook(domain.Email, toJSON(t, []fields{resultEvent("a", s.rows("true")[0], "delivered", "")}), time.Now())
	testkit.Eventually(t, testWait, "the late result", func() bool { return s.count("status = 'delivered'") == 1 })
}

func TestUnclear_RestartedProviderSaysItDoesNotKnow(t *testing.T) {
	t.Parallel()
	s := sendStack(t)
	s.provider.scenario(domain.SMS, fields{"webhooks": fields{"drop": true}, "responses": []fields{{"status": 202, "no_reply": true}}})
	s.work()
	s.sending(people{domain.SMS: 5})
	testkit.Eventually(t, testWait, "the acceptance", func() bool { return len(s.provider.messages()) == 5 })
	s.provider.restart()
	testkit.Eventually(t, testWait, "the unclear answer", func() bool { return s.count("status = 'unknown'") == 5 })
	for n := range 3 {
		s.hurry()
		testkit.Eventually(t, testWait, "a question", func() bool { return s.provider.lookups() > n })
		testkit.Eventually(t, testWait, "its note", func() bool { return s.count("status = 'unknown' AND next_check_at > now()") == 5 })
	}
	if n := len(s.provider.requests()); n != 1 || s.count("not_found_answers = 0") != 5 {
		t.Errorf("%d requests, a provider without memory counts as an answer", n)
	}
}

func TestUnclear_DatabaseOutageAfterTheAnswerHeals(t *testing.T) {
	t.Parallel()
	s := sendStack(t)
	s.provider.scenario(domain.SMS, fields{"webhooks": fields{"drop": true}})
	proxy := testkit.NewProxy(t, s.dbURL().Host)
	proxy.Open(t)
	next := s.provider.hold()
	through := s.dbURL()
	through.Host = proxy.Addr
	stop := s.workOn(through.String())
	id := s.sending(people{domain.SMS: 5})
	s.provider.waitForRequests(1)
	proxy.Close()
	next()
	testkit.Eventually(t, testWait, "five failed tries", func() bool {
		return strings.Count(s.logged.String(), "saving a batch failed") >= 4 // the fifth goes to River's own log
	})
	if s.count("status = 'sending'") != 5 {
		t.Fatal("something was written")
	}
	proxy.Open(t)
	s.provider.open()
	stop()
	s.rescue()
	s.work()
	s.waitForStatus(id, domain.ProviderSent)
	if n := len(s.provider.requests()); n != 1 {
		t.Errorf("%d requests", n)
	}
}

func TestShutdown_LeavesNothingUnclear(t *testing.T) {
	t.Parallel()
	s := sendStack(t)
	s.provider.scenario(domain.SMS, fields{"webhooks": fields{"drop": true}})
	next := s.provider.hold()
	stop := s.work()
	s.sending(people{domain.SMS: 250})
	first := batchOf(t, s.provider.waitForRequests(1)[0])
	done := make(chan struct{})
	go func() { stop(); close(done) }()
	next()
	select {
	case <-done:
	case <-time.After(testWait):
		t.Fatal("the worker does not stop")
	}
	if sent, unclear := s.count("status = 'provider_sent'"), s.count("status IN ('sending', 'unknown')"); sent < domain.TurnSize || unclear != 0 {
		t.Errorf("%d people served and %d unclear after the shutdown", sent, unclear)
	}
	if _, isFound, err := s.receipts().Find(context.WithoutCancel(t.Context()), first); err != nil || !isFound {
		t.Errorf("the last receipt is missing: %v", err)
	}
}

func TestPostgres_HangingConnectionDoesNotHoldItsRequest(t *testing.T) {
	t.Parallel()
	db := testkit.NewDB(t, testkit.Seeded)
	at, err := url.Parse(db.URL)
	if err != nil {
		t.Fatal(err)
	}
	proxy := testkit.NewProxy(t, at.Host)
	proxy.Open(t)
	at.Host = proxy.Addr
	pool, err := postgres.Open(t.Context(), at.String())
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	resume := proxy.Stall()
	begin := time.Now()
	err = pool.Ping(t.Context())
	if took := time.Since(begin); err == nil || took > 10*time.Second {
		t.Errorf("the request ended after %v with %v", took, err)
	}
	resume()
	if err := pool.Ping(t.Context()); err != nil {
		t.Errorf("a new connection after the hang: %v", err)
	}
}
