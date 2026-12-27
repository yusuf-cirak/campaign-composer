package test

import (
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/test/testkit"
)

func cancelPath(id string, channel domain.Channel) string {
	return "/campaigns/" + id + "/channels/" + string(channel) + "/cancel"
}

func (v *visitor) cancel(id string, channel domain.Channel) state {
	v.Helper()
	return parse(v, v.post(cancelPath(id, channel), "", struct{}{}, http.StatusOK))
}

func (s *stack) channelStatus(id string, channel domain.Channel) string {
	s.Helper()
	return testkit.Query[string](s, s.db, `SELECT status || ' ' || coalesce(cancel_reason, '-') FROM campaign_channels
		WHERE campaign_id = $1 AND channel = $2`, id, channel)
}

func (s *stack) batchesOf(id string, channel domain.Channel) int {
	s.Helper()
	return testkit.Query[int](s, s.db, "SELECT count(DISTINCT batch_id) FROM deliveries WHERE campaign_id = $1 AND channel = $2", id, channel)
}

func TestCancel_StopsOneChannelForGood(t *testing.T) {
	t.Parallel()
	s := sendStack(t)
	s.provider.scenario(domain.SMS, fields{})
	s.provider.scenario(domain.Email, fields{})
	v, id := s.trackable(people{domain.SMS: 1200, domain.Email: 700})
	other := s.addCampaign(people{domain.SMS: 300})
	page := v.watch(id, "")
	s.work()
	testkit.Eventually(t, testWait, "the channel to send", func() bool { return s.batchesOf(id, domain.SMS) >= 2 })

	got := v.cancel(id, domain.SMS)
	answered := time.Now()
	batches := s.batchesOf(id, domain.SMS)
	if d := got.delivery(domain.SMS); d.Status == "sending" || d.CancelReason == nil || *d.CancelReason != "user" || d.sum() != 1200 {
		t.Errorf("the answer shows %+v", d)
	}
	page.until("the cancellation in another tab", func(got state) bool { return got.delivery(domain.SMS).Status != "sending" })
	if took := time.Since(answered); took > 2*time.Second {
		t.Errorf("the other tab learned it after %v", took)
	}
	last := page.until("the end", func(got state) bool { return isCompleted(got) && got.delivery(domain.Email).Counts["awaiting"] == 0 })
	sms, email := last.delivery(domain.SMS), last.delivery(domain.Email)
	if sms.Status != "cancelled" || sms.Counts["skipped"] < 500 || sms.Counts["pending"]+sms.Counts["retry"] != 0 ||
		len(sms.Reasons) != 1 || sms.Reasons[0].Reason != "cancelled" {
		t.Errorf("%+v", sms)
	}
	if email.Status != "completed" || email.Counts["skipped"] != 0 {
		t.Errorf("the other channel: %+v", email)
	}
	if after := s.batchesOf(id, domain.SMS); after != batches {
		t.Errorf("%d batches, %d when the answer came", after, batches)
	}
	testkit.Eventually(t, testWait, "the other campaign", func() bool { return s.visitorStatus(other) == "completed" })
	if n := s.count("campaign_id = $1 AND status = 'skipped'", other); n != 0 {
		t.Errorf("%d people of another campaign skipped", n)
	}
}

func TestCancel_AnswersToTheWrongMoment(t *testing.T) {
	t.Parallel()
	s := sendStack(t)
	s.provider.scenario(domain.SMS, fields{})
	s.provider.scenario(domain.Email, fields{})
	s.pause(domain.Channels[:]...)
	v, id := s.trackable(people{domain.SMS: 5000, domain.Email: 5})
	wants := func(r reply, status int, code string) {
		t.Helper()
		if body := v.expect(r, status); code != "" && body != `{"code":"`+code+`"}` {
			t.Errorf("got %s, want %s", body, code)
		}
	}
	wants(s.visitor().send(http.MethodPost, cancelPath(id, domain.SMS), "", struct{}{}), http.StatusNotFound, "not_found")
	wants(v.send(http.MethodPost, cancelPath(id, "fax"), "", struct{}{}), http.StatusBadRequest, "invalid_request")
	wants(v.send(http.MethodPost, cancelPath(v.startCampaign(), domain.SMS), "", struct{}{}), http.StatusConflict, "channel_state_changed")
	if got := s.channelStatus(id, domain.SMS); got != "sending -" {
		t.Fatalf("the channel is %s", got)
	}
	// Two tabs, and a few impatient clicks.
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			r := v.send(http.MethodPost, cancelPath(id, domain.SMS), "", struct{}{})
			if r.err != nil || r.status != http.StatusOK {
				t.Errorf("%+v", r)
			} else if d := parse(t, r.body).delivery(domain.SMS); d.Status != "cancelling" {
				t.Errorf("%+v", d)
			}
		})
	}
	wg.Wait()
	if n := testkit.Query[int](t, s.db, "SELECT count(*) FROM river.river_job WHERE kind = 'channel.cancel'"); n != 1 {
		t.Errorf("%d cancel jobs", n)
	}
	s.work()
	testkit.Eventually(t, testWait, "the channel to end", func() bool { return s.channelStatus(id, domain.SMS) == "cancelled user" })
	if got := v.cancel(id, domain.SMS); got.Status != "sending" || got.delivery(domain.SMS).Status != "cancelled" {
		t.Errorf("asked again: %+v", got)
	}
	v.cancel(id, domain.Email)
	if got := v.reaches(id, "completed"); got.delivery(domain.Email).Counts["skipped"] != 5 {
		t.Errorf("%+v", got)
	}
	done := s.addCampaign(people{domain.SMS: 5})
	testkit.Exec(t, s.db, "UPDATE campaigns SET owner_id = (SELECT owner_id FROM campaigns WHERE id = $1) WHERE id = $2", id, done)
	testkit.Exec(t, s.db, "UPDATE channel_state SET paused_until = NULL, pause_reason = NULL")
	s.wake()
	testkit.Eventually(t, testWait, "a campaign to complete", func() bool { return s.visitorStatus(done) == "completed" })
	wants(v.send(http.MethodPost, cancelPath(done, domain.SMS), "", struct{}{}), http.StatusConflict, "channel_state_changed")
}

func TestCancel_WhileARequestIsOnItsWay(t *testing.T) {
	t.Parallel()
	const total, sent = 250, domain.TurnSize
	for name, tt := range map[string]struct {
		answer    fields
		delivered int
	}{
		"accepted":       {fields{"status": 202}, sent},
		"without answer": {fields{"status": 202, "no_reply": true}, sent},
		"429":            {fields{"status": 429, "retry_after": "30"}, 0},
		"503":            {fields{"status": 503}, 0},
		"500":            {fields{"status": 500}, 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := sendStack(t)
			s.provider.scenario(domain.SMS, fields{"responses": []fields{tt.answer}})
			v, id := s.trackable(people{domain.SMS: total})
			next := s.provider.hold()
			s.work()
			s.provider.waitForRequests(1)
			if d := v.cancel(id, domain.SMS).delivery(domain.SMS); d.Status != "cancelling" {
				t.Errorf("%+v", d)
			}
			next()
			s.provider.open()
			testkit.Eventually(t, testWait, "the channel to end", func() bool {
				if s.count("status = 'unknown'") > 0 {
					s.hurry()
				}
				return s.channelStatus(id, domain.SMS) == "cancelled user"
			})
			testkit.Eventually(t, testWait, "the results", func() bool { return s.count("status = 'delivered'") == tt.delivered })
			if n := s.count("status = 'skipped' AND reason = 'cancelled'"); n != total-tt.delivered {
				t.Errorf("%d people skipped", n)
			}
			if n := len(s.provider.requests()); n != 1 {
				t.Errorf("%d requests", n)
			}
		})
	}
}

func TestCancel_BySystemWhenEverybodyRefusesTheText(t *testing.T) {
	t.Parallel()
	s := sendStack(t)
	s.provider.scenario(domain.Email, fields{})
	s.pause(domain.Channels[:]...)
	refused, other := s.addCampaign(people{domain.SMS: 250, domain.Email: 5}), s.addCampaign(people{domain.SMS: 150})
	testkit.Exec(t, s.db, `UPDATE deliveries d SET customer_id = n.customer_id
		FROM (SELECT customer_id, row_number() OVER (ORDER BY customer_id DESC) AS n FROM customer_consents WHERE channel = 'sms' AND allowed) n,
			(SELECT id, row_number() OVER () AS n FROM deliveries WHERE campaign_id = $1) o
		WHERE d.id = o.id AND n.n = o.n`, other) // people who refuse nothing
	s.provider.scenario(domain.SMS, fails(s.addresses(refused, domain.SMS), slices.Repeat([]string{"30007"}, 250)...))
	s.begin()
	s.work()
	for _, id := range []string{refused, other} {
		testkit.Eventually(t, testWait, "the campaign to complete", func() bool { return s.visitorStatus(id) == "completed" })
	}
	for id, want := range map[string]string{refused: "cancelled content_rejected", other: "completed -"} {
		if got := s.channelStatus(id, domain.SMS); got != want {
			t.Errorf("the channel is %s, want %s", got, want)
		}
	}
	if got := s.channelStatus(refused, domain.Email); got != "completed -" {
		t.Errorf("the other channel is %s", got)
	}
	if failed, skipped := s.count("campaign_id = $1 AND status = 'failed'", refused), s.count("campaign_id = $1 AND status = 'skipped'", refused); failed+skipped != 250 || skipped < 50 {
		t.Errorf("%d people failed and %d skipped", failed, skipped)
	}
}

func TestCancel_NotBySystem(t *testing.T) {
	t.Parallel()
	refusal := fields{"status": "failed", "error_code": "30007"}
	for name, tt := range map[string]struct {
		outcomes []fields
		people   int
	}{
		"one person was reached":   {[]fields{{"status": "delivered", "times": 1}, refusal}, 250},
		"everybody has a landline": {[]fields{{"error_code": "30006"}}, 250},
		"it was the last batch":    {[]fields{refusal}, 50},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := sendStack(t)
			s.provider.scenario(domain.SMS, fields{"outcomes": tt.outcomes})
			id := s.sending(people{domain.SMS: tt.people})
			s.work()
			testkit.Eventually(t, testWait, "the campaign to complete", func() bool { return s.visitorStatus(id) == "completed" })
			if got := s.channelStatus(id, domain.SMS); got != "completed -" || s.count("status = 'skipped'") != 0 {
				t.Errorf("the channel is %s", got)
			}
		})
	}
}

func TestCancel_HugeChannelSurvivesACrashAndBlocksNobody(t *testing.T) {
	t.Parallel()
	const huge = 100_000
	s := sendStack(t)
	s.pause(domain.Channels[:]...)
	v, id := s.trackable(people{domain.Email: 5})
	testkit.Exec(t, s.db, `INSERT INTO customers (id, first_name, last_name, email, phone, city, birth_date, gender, registered_at)
		SELECT 1000000 + n, first_name, last_name, 'x' || n || '@example.com', '+9999' || n, city, birth_date, gender, registered_at
		FROM generate_series(1, $1) n, (SELECT * FROM customers ORDER BY id LIMIT 1) c`, huge-5)
	testkit.Exec(t, s.db, "INSERT INTO deliveries (campaign_id, customer_id, channel, status) SELECT $1, id, 'email', 'pending' FROM customers WHERE id > 1000000", id)
	testkit.Exec(t, s.db, "UPDATE campaign_stats SET count = $2 WHERE campaign_id = $1", id, huge)
	testkit.Exec(t, s.db, "UPDATE campaign_channels SET target_count = $2 WHERE campaign_id = $1", id, huge)
	other := s.addCampaign(people{domain.Email: 600})
	waiting := func() int { return s.count("campaign_id = $1 AND status = 'pending'", id) }

	kill := s.startWorker(newHeldAI(t))
	if d := v.cancel(id, domain.Email).delivery(domain.Email); d.Status != "cancelling" {
		t.Fatalf("%+v", d)
	}
	testkit.Eventually(t, testWait, "the first people to be skipped", func() bool { return waiting() < huge })
	kill()
	left := waiting()
	if left == 0 {
		t.Fatal("the job was done before the kill, so this proves nothing")
	}
	s.rescue()
	s.begin()
	begin := time.Now()
	s.work()
	testkit.Eventually(t, testWait, "everybody to be skipped", func() bool { return s.channelStatus(id, domain.Email) == "cancelled user" })
	meanwhile := len(s.provider.requests())
	t.Logf("%d people were left after the kill, skipped in %v", left, time.Since(begin))
	if meanwhile+s.missedTurns() == 0 {
		t.Error("the other campaign had no turn during the cancellation")
	}
	s.waitForStatus(other, domain.ProviderSent)
	if n := s.count("campaign_id = $1 AND reason = 'cancelled'", id); n != huge || len(s.provider.messages()) != 600 {
		t.Errorf("%d people skipped, %d messages", n, len(s.provider.messages()))
	}
}
