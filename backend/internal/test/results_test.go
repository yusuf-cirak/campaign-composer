package test

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"smart-campaign-composer/internal/application/delivery"
	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/infrastructure/provider"
	"smart-campaign-composer/internal/infrastructure/river"
	"smart-campaign-composer/internal/test/testkit"
)

// webhook posts a body the way the provider does and returns the status.
func (s *stack) webhook(channel domain.Channel, body string, at time.Time) int {
	status, err := s.tryWebhook(channel, body, at)
	if err != nil {
		s.Error(err)
	}
	return status
}

func (s *stack) tryWebhook(channel domain.Channel, body string, at time.Time) (int, error) {
	timestamp := strconv.FormatInt(at.Unix(), 10)
	mac := hmac.New(sha256.New, []byte(testWebhookSecret))
	mac.Write([]byte(timestamp + "." + body))
	request, err := http.NewRequest(http.MethodPost, "http://"+s.addr+"/webhooks/"+string(channel), strings.NewReader(body))
	if err != nil {
		return 0, err
	}
	request.Header.Set(provider.TimestampHeader, timestamp)
	request.Header.Set(provider.SignatureHeader, hex.EncodeToString(mac.Sum(nil)))
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return 0, err
	}
	_, _ = io.Copy(io.Discard, response.Body)
	_ = response.Body.Close()
	return response.StatusCode, nil
}

// row is a delivery as the provider knows it.
type row struct{ ID, Batch string }

func (s *stack) rows(condition string, args ...any) []row {
	s.Helper()
	text := testkit.Query[[]string](s, s.db, "SELECT coalesce(array_agg(id || ' ' || coalesce(batch_id::text, '') ORDER BY id), '{}') FROM deliveries WHERE "+condition, args...)
	rows := make([]row, len(text))
	for i, t := range text {
		rows[i].ID, rows[i].Batch, _ = strings.Cut(t, " ")
	}
	return rows
}

func resultEvent(id string, r row, status, code string) fields {
	return fields{
		"event_id": id, "occurred_at": time.Now(), "status": status, "error_code": code, "to": "+905551112233",
		"tags": fields{"delivery_id": r.ID, "batch_id": r.Batch},
	}
}

// acceptedStack has a campaign whose messages the provider took, with one batch per channel, and no results.
func acceptedStack(t *testing.T, sizes people) (s *stack, id string) {
	t.Helper()
	s = sendStack(t)
	stop := s.work()
	id = s.sending(sizes)
	s.waitForStatus(id, domain.ProviderSent)
	stop()
	return s, id
}

func (s *stack) results() *delivery.Results {
	s.Helper()
	return delivery.NewResults(s.store(), provider.NewClient(s.provider.URL, testProviderKey), testRetryWaits, s.log)
}

func (s *stack) count(condition string, args ...any) int {
	s.Helper()
	return testkit.Query[int](s, s.db, "SELECT count(*) FROM deliveries WHERE "+condition, args...)
}

// counted reads a metric of this process.
func counted(t *testing.T, name string, labels ...attribute.KeyValue) int64 {
	t.Helper()
	var all metricdata.ResourceMetrics
	if err := metrics.Collect(t.Context(), &all); err != nil {
		t.Fatal(err)
	}
	total := int64(0)
	for _, scope := range all.ScopeMetrics {
		for _, m := range scope.Metrics {
			sum, ok := m.Data.(metricdata.Sum[int64])
			if m.Name != name || !ok {
				continue
			}
			for _, point := range sum.DataPoints {
				if !slices.ContainsFunc(labels, func(l attribute.KeyValue) bool {
					value, ok := point.Attributes.Value(l.Key)
					return !ok || value != l.Value
				}) {
					total += point.Value
				}
			}
		}
	}
	return total
}

func TestResults_WebhookIsCheckedBeforeItIsStored(t *testing.T) {
	t.Parallel()
	s, _ := acceptedStack(t, people{domain.SMS: 2})
	rows, now := s.rows("true"), time.Now()
	good := toJSON(t, []fields{resultEvent("e1", rows[0], "delivered", "")})
	for name, tt := range map[string]struct {
		body string
		at   time.Time
		want int
	}{
		"six minutes old": {good, now.Add(-6 * time.Minute), 403},
		"duplicate field": {strings.Replace(good, `"to"`, `"status":"failed","to"`, 1), now, 400},
		"broken":          {good[:len(good)-2], now, 400},
	} {
		if got := s.webhook(domain.SMS, tt.body, tt.at); got != tt.want {
			t.Errorf("%s: %d, want %d", name, got, tt.want)
		}
	}
	// The server may hang up before it has read everything.
	if got, err := s.tryWebhook(domain.SMS, good+strings.Repeat(" ", 1<<20), now); got != http.StatusRequestEntityTooLarge && err == nil {
		t.Errorf("more than one MB: %d", got)
	}
	unsigned, err := http.Post("http://"+s.addr+"/webhooks/sms", "application/json", bytes.NewBufferString(good))
	if err != nil {
		t.Fatal(err)
	}
	_ = unsigned.Body.Close()
	if n := testkit.Query[int](t, s.db, "SELECT count(*) FROM webhook_events"); unsigned.StatusCode != http.StatusForbidden || n != 0 {
		t.Errorf("unsigned: %d, %d events stored", unsigned.StatusCode, n)
	}
	mixed := toJSON(t, []any{fields{"event_id": 7}, resultEvent("e2", row{ID: newKey(), Batch: newKey()}, "delivered", ""), resultEvent("e1", rows[0], "delivered", "")})
	if got := s.webhook(domain.SMS, mixed, now); got != 200 {
		t.Fatalf("an event of the future format stops the others: %d", got)
	}
	s.work()
	testkit.Eventually(t, testWait, "the results", func() bool { return s.count("status = 'delivered'") == 1 })
	testkit.Eventually(t, testWait, "the events to be done", func() bool {
		return testkit.Query[bool](t, s.db, "SELECT bool_and(processed_at IS NOT NULL) FROM webhook_events")
	})
	for _, line := range []string{"webhook events were not usable", "webhook events name unknown deliveries"} {
		testkit.Eventually(t, testWait, line, func() bool { return strings.Contains(s.logged.String(), line) })
	}
	stored := testkit.Query[string](t, s.db, "SELECT string_agg(e::text, ' ') FROM webhook_events e")
	if strings.Contains(stored, "555111") || strings.Contains(s.logged.String(), "555111") {
		t.Error("the address was stored or logged")
	}
}

func TestResults_TwentyCopiesCountOnce(t *testing.T) {
	t.Parallel()
	s, _ := acceptedStack(t, people{domain.SMS: 3})
	s.work()
	body := toJSON(t, []fields{resultEvent("same", s.rows("true")[0], "undelivered", "30006")})
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			if got := s.webhook(domain.SMS, body, time.Now()); got != 200 {
				t.Errorf("answered %d", got)
			}
		})
	}
	wg.Wait()
	testkit.Eventually(t, testWait, "the result", func() bool { return s.count("status = 'failed' AND reason = 'landline'") == 1 })
	if n := testkit.Query[int](t, s.db, "SELECT count(*) FROM webhook_events"); n != 1 {
		t.Errorf("%d events", n)
	}
	s.checkCounters()
}

func TestResults_ResultBeforeOurOwnNoteStays(t *testing.T) {
	t.Parallel()
	s := sendStack(t)
	s.provider.scenario(domain.SMS, fields{"responses": []fields{{"status": 202, "no_reply": true}}}) // the webhook overtakes the answer
	s.work()
	id := s.sending(people{domain.SMS: 5})
	s.waitForStatus(id, domain.Delivered)
	if s.unfinishedJobs(domain.SMS) == 0 {
		t.Error("the request was over before the results came")
	}
	s.waitForChainEnd(domain.SMS)
	if n := s.count("status = 'delivered' AND attempts = 1"); n != 5 || len(s.provider.requests()) != 1 {
		t.Errorf("%d results left after %d requests", n, len(s.provider.requests()))
	}
}

func TestResults_KilledWorkerLosesNothing(t *testing.T) {
	t.Parallel()
	s, _ := acceptedStack(t, people{domain.SMS: 50})
	var events []fields
	for i, r := range s.rows("true") {
		events = append(events, resultEvent(fmt.Sprint("e", i), r, "delivered", ""))
	}
	release := s.hold("SELECT 1 FROM campaigns FOR UPDATE") // the last step before the commit
	kill := s.startWorker(newHeldAI(t))
	if got := s.webhook(domain.SMS, toJSON(t, events), time.Now()); got != 200 {
		t.Fatal(got)
	}
	s.waitForBlocked()
	kill()
	release()
	if n := s.count("status = 'delivered'"); n != 0 {
		t.Fatalf("%d results of the killed worker", n)
	}
	testkit.Exec(t, s.db, "UPDATE river.river_job SET state = 'available', scheduled_at = now() WHERE kind = 'webhook.process' AND state = 'running'") // the rescue
	s.work()
	testkit.Eventually(t, testWait, "the campaign to complete", func() bool {
		return testkit.Query[string](t, s.db, "SELECT status FROM campaigns") == "completed"
	})
	if n := testkit.Query[int](t, s.db, "SELECT count FROM campaign_stats WHERE status = 'delivered'"); n != 50 {
		t.Errorf("%d delivered", n)
	}
}

// late moves everything about the sent messages into the past.
func (s *stack) late(by time.Duration) {
	s.Helper()
	testkit.Exec(s, s.db, "UPDATE deliveries SET provider_sent_at = provider_sent_at - $1::interval, next_check_at = now() WHERE status = 'provider_sent'", by)
}

func TestResults_CheckFindsWhatNoWebhookBrought(t *testing.T) {
	t.Parallel()
	s, id := acceptedStack(t, people{domain.SMS: 120, domain.Email: 20})
	if s.count("next_check_at < now() + interval '4 minutes'") != 0 {
		t.Error("the first question comes too early")
	}
	s.late(6 * time.Minute)
	s.work() // the check runs at the start and once a minute
	s.waitForStatus(id, domain.Delivered)
	if got := s.visitorStatus(id); got != "completed" {
		t.Errorf("the campaign is %s", got)
	}
}

func (s *stack) visitorStatus(id string) string {
	s.Helper()
	return testkit.Query[string](s, s.db, "SELECT status FROM campaigns WHERE id = $1", id)
}

func TestResults_WithoutAnAnswerNobodyIsJudgedEarly(t *testing.T) {
	t.Parallel()
	s := sendStack(t)
	quiet := fields{"webhooks": fields{"drop": true, "delay_ms": 3_600_000}}
	s.provider.scenario(domain.SMS, quiet) // the provider itself has no result yet
	stop := s.work()
	id := s.sending(people{domain.SMS: 5})
	s.waitForStatus(id, domain.ProviderSent)
	stop()
	check := func() {
		t.Helper()
		if err := s.results().Check(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	s.late(6 * time.Minute)
	check()
	if n := s.count("status = 'provider_sent' AND next_check_at BETWEEN now() + interval '10 minutes' AND now() + interval '12 minutes'"); n != 5 {
		t.Errorf("%d people are asked about again after twice the time", n)
	}
	s.provider.scenario(domain.SMS, fields{"queries": fields{"responses": []fields{{"status": 503}}}, "webhooks": fields{"drop": true}})
	testkit.Exec(t, s.db, "UPDATE deliveries SET next_check_at = now()")
	check()
	if n := s.count("status = 'provider_sent' AND next_check_at < now() + interval '1 minute'"); n != 5 {
		t.Errorf("%d people are asked about in the next round", n)
	}
	s.late(time.Hour)
	check()
	if n := s.count("status = 'unconfirmed' AND reason = 'no_result'"); n != 5 || s.visitorStatus(id) != "completed" {
		t.Fatalf("%d people given up, the campaign is %s", n, s.visitorStatus(id))
	}
	// The truth arrives after all. Neither a failure nor a delivery starts a new message.
	rows := s.rows("true")
	s.work()
	s.webhook(domain.SMS, toJSON(t, []fields{resultEvent("a", rows[0], "delivered", ""), resultEvent("b", rows[1], "undelivered", "30003")}), time.Now())
	testkit.Eventually(t, testWait, "the late results", func() bool {
		return s.count("status = 'delivered'") == 1 && s.count("status = 'failed' AND reason = 'unreachable'") == 1
	})
	if n := len(s.provider.requests()); n != 1 {
		t.Errorf("%d requests", n)
	}
}

func TestResults_SameResultFromBothWaysCountsOnce(t *testing.T) {
	t.Parallel()
	s, _ := acceptedStack(t, people{domain.SMS: 30})
	s.provider.scenario(domain.SMS, fields{"webhooks": fields{"drop": true}})
	s.late(6 * time.Minute)
	var events []fields
	for i, r := range s.rows("true") {
		events = append(events, resultEvent(fmt.Sprint("e", i), r, "delivered", ""))
	}
	release := s.hold("SELECT 1 FROM campaign_channels FOR UPDATE")
	s.webhook(domain.SMS, toJSON(t, events), time.Now())
	done := make(chan error, 2)
	go func() { done <- s.results().Check(context.Background()) }()
	go func() { done <- s.results().Process(context.Background()) }()
	s.waitForBlockedSessions(2)
	release()
	for range 2 {
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
	if n := s.count("status = 'delivered' AND attempts = 1"); n != 30 {
		t.Errorf("%d delivered", n)
	}
	s.checkCounters()
}

func TestResults_ChannelsEndWhenNothingCanHappenAnyMore(t *testing.T) {
	t.Parallel()
	s, id := acceptedStack(t, people{domain.SMS: 2, domain.Email: 2})
	status := func(channel domain.Channel) string {
		return testkit.Query[string](t, s.db, "SELECT status FROM campaign_channels WHERE channel = $1", channel)
	}
	if status(domain.Email) != "completed" || status(domain.SMS) != "sending" || s.visitorStatus(id) != "sending" {
		t.Fatalf("before any result: email %s, sms %s", status(domain.Email), status(domain.SMS))
	}
	s.work()
	sms, email := s.rows("channel = 'sms'"), s.rows("channel = 'email'")
	s.webhook(domain.SMS, toJSON(t, []fields{resultEvent("a", sms[0], "delivered", "")}), time.Now())
	testkit.Eventually(t, testWait, "the first result", func() bool { return s.count("status = 'delivered'") == 1 })
	if status(domain.SMS) != "sending" {
		t.Error("sms ended before its last result")
	}
	s.webhook(domain.SMS, toJSON(t, []fields{resultEvent("b", sms[1], "failed", "99999")}), time.Now())
	testkit.Eventually(t, testWait, "the campaign to end", func() bool { return s.visitorStatus(id) == "completed" })
	if s.count("status = 'failed' AND reason = 'unrecognized_error'") != 1 || !strings.Contains(s.logged.String(), `"code":"99999"`) {
		t.Error("the unknown code is not visible")
	}
	if counted(t, "scc_delivery_results", attribute.String("reason", "unrecognized_error")) == 0 {
		t.Error("the unknown code is not counted")
	}
	s.webhook(domain.Email, toJSON(t, []fields{resultEvent("c", email[0], "delivered", ""), resultEvent("d", email[1], "undelivered", "5.1.1")}), time.Now())
	testkit.Eventually(t, testWait, "email results after the end", func() bool {
		return testkit.Query[int](t, s.db, "SELECT count(*) FROM campaign_stats WHERE channel = 'email' AND count = 1 AND (status = 'delivered' OR reason = 'mailbox_not_found')") == 2
	})
}

func decideNow(ch domain.CampaignChannel, rows []domain.Delivery, results []domain.Result) domain.ResultEffects {
	return domain.ApplyResults(ch, rows, results, testRetryWaits, time.Now())
}

// Two transactions bring the last two results at the same time, a hundred times over.
func TestResults_LastTwoResultsCloseTheCampaign(t *testing.T) {
	t.Parallel()
	for name, sizes := range map[string]people{
		"one channel": {domain.SMS: 2}, "two channels": {domain.SMS: 1, domain.Email: 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, id := acceptedStack(t, sizes)
			store := s.store()
			rows := s.rows("true")
			for round := range 100 {
				testkit.Exec(t, s.db, "UPDATE deliveries SET status = 'provider_sent', provider_sent_at = now(), next_check_at = now()")
				testkit.Exec(t, s.db, "DELETE FROM campaign_stats")
				testkit.Exec(t, s.db, "INSERT INTO campaign_stats (campaign_id, channel, status, count) SELECT campaign_id, channel, status, count(*) FROM deliveries GROUP BY 1, 2, 3")
				testkit.Exec(t, s.db, "UPDATE campaign_channels SET status = 'sending', finished_at = NULL")
				testkit.Exec(t, s.db, "UPDATE campaigns SET status = 'sending', finished_at = NULL")
				if len(sizes) == 2 { // email waits for nobody, so its last person is still on the way
					testkit.Exec(t, s.db, "UPDATE deliveries SET status = 'sending', provider_sent_at = NULL, next_check_at = NULL WHERE channel = 'email'")
					testkit.Exec(t, s.db, "UPDATE campaign_stats SET status = 'sending' WHERE channel = 'email'")
				}
				var wg sync.WaitGroup
				for i, r := range rows {
					var parsed domain.Result
					parsed.Status = domain.ResultDelivered
					if err := parsed.Delivery.UnmarshalText([]byte(r.ID)); err != nil {
						t.Fatal(err)
					}
					if err := parsed.Batch.UnmarshalText([]byte(r.Batch)); err != nil {
						t.Fatal(err)
					}
					if _, err := store.StoreEvents(t.Context(), []domain.WebhookEvent{{ID: fmt.Sprint(round, "-", i), OccurredAt: time.Now(), Result: parsed}}); err != nil {
						t.Fatal(err)
					}
				}
				for range rows {
					wg.Go(func() {
						if n, _, err := store.ProcessEvents(context.Background(), 1, decideNow); n != 1 || err != nil {
							t.Errorf("%d events, %v", n, err)
						}
					})
				}
				wg.Wait()
				if got := s.visitorStatus(id); got != "completed" {
					t.Fatalf("round %d: the campaign is %s", round, got)
				}
			}
		})
	}
}

func TestResults_EverythingAtOnceNeverDeadlocks(t *testing.T) {
	t.Parallel()
	s := sendStack(t)
	busy := fields{"webhooks": fields{"duplicate": true, "shuffle": true}, "outcomes": []fields{
		{"error_code": "30006", "times": 40}, {"status": "failed", "error_code": "21610", "times": 40}, {"error_code": "30007", "times": 5},
	}}
	for _, channel := range domain.Channels {
		s.provider.scenario(channel, busy)
	}
	for range 3 {
		s.work()
	}
	sizes := people{domain.SMS: 500, domain.Email: 500}
	ids := []string{s.sending(sizes), s.sending(sizes)}
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for range 2 {
		results := s.results()
		wg.Go(func() {
			for {
				select {
				case <-stop:
					return
				case <-time.After(20 * time.Millisecond): // leaves room for the tests beside this one
				}
				_, err := s.db.Exec(context.Background(), "UPDATE deliveries SET next_check_at = now() WHERE id IN (SELECT id FROM deliveries WHERE status = 'provider_sent' ORDER BY id FOR UPDATE SKIP LOCKED)")
				if err == nil {
					err = results.Check(context.Background())
				}
				if err != nil {
					t.Error(err)
					return
				}
			}
		})
	}
	for _, id := range ids {
		testkit.Eventually(t, 2*testWait, "the campaign to complete", func() bool {
			s.checkCounters()
			return s.visitorStatus(id) == "completed"
		})
	}
	close(stop)
	wg.Wait()
	testkit.Exec(t, s.db, "SELECT pg_stat_force_next_flush()")
	if n := testkit.Query[int](t, s.db, "SELECT deadlocks FROM pg_stat_database WHERE datname = current_database()"); n != 0 {
		t.Errorf("%d deadlocks", n)
	}
	if strings.Contains(s.logged.String(), "40P01") {
		t.Error("a deadlock was logged")
	}
}

func TestResults_TimerFindsEventsWithoutAJob(t *testing.T) {
	t.Parallel()
	s, _ := acceptedStack(t, people{domain.SMS: 1})
	s.webhook(domain.SMS, toJSON(t, []fields{resultEvent("a", s.rows("true")[0], "delivered", "")}), time.Now())
	testkit.Exec(t, s.db, "DELETE FROM river.river_job WHERE kind = $1", river.ProcessWebhooksArgs{}.Kind())
	s.work()
	testkit.Eventually(t, testWait, "the result", func() bool { return s.count("status = 'delivered'") == 1 })
}

func TestCleanup_RemovesRowsAfterAWeekAndKeepsCounters(t *testing.T) {
	t.Parallel()
	s, old := acceptedStack(t, people{domain.Email: 3})
	stop := s.work()
	recent := s.sending(people{domain.Email: 2})
	s.waitForStatus(recent, domain.ProviderSent)
	stop()
	before := testkit.Query[string](t, s.db, "SELECT string_agg(s::text, ' ' ORDER BY s) FROM campaign_stats s")
	testkit.Exec(t, s.db, "UPDATE campaigns SET finished_at = now() - CASE WHEN id = $1 THEN interval '7 days 1 hour' ELSE interval '6 days' END", old)
	for id, processed := range map[string]string{"old": "now() - interval '7 days 1 hour'", "recent": "now() - interval '6 days'", "waiting": "NULL"} {
		testkit.Exec(t, s.db, "INSERT INTO webhook_events (event_id, delivery_id, batch_id, status, occurred_at, received_at, processed_at) VALUES ($1, uuidv7(), uuidv7(), 'delivered', now(), now() - interval '8 days', "+processed+")", id)
	}
	if err := delivery.NewCleanup(s.store()).Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	events := testkit.Query[[]string](t, s.db, "SELECT array_agg(event_id ORDER BY event_id) FROM webhook_events")
	if s.count("campaign_id = $1", old) != 0 || s.count("campaign_id = $1", recent) != 2 || !slices.Equal(events, []string{"recent", "waiting"}) {
		t.Errorf("%d old and %d recent rows, events %v", s.count("campaign_id = $1", old), s.count("campaign_id = $1", recent), events)
	}
	if after := testkit.Query[string](t, s.db, "SELECT string_agg(s::text, ' ' ORDER BY s) FROM campaign_stats s"); after != before {
		t.Errorf("the counters changed from %s to %s", before, after)
	}
	testkit.Exec(t, s.db, "DELETE FROM campaign_stats WHERE campaign_id = $1", old) // the common check compares with the rows
	testkit.Exec(t, s.db, "UPDATE campaign_channels SET target_count = 0 WHERE campaign_id = $1", old)
}
