package test

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"smart-campaign-composer/internal/application/delivery"
	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/test/testkit"
)

const testPhone, testEmail = "+905551112233", "biri@example.com"

// refusal is a 400 in the provider's own format. It names people by their position.
func refusal(positions ...int) string {
	parts := make([]string, len(positions))
	for i, p := range positions {
		parts[i] = fmt.Sprintf(`{"code": 21614, "message": "%s %s", "context": "$.to[%d].address"}`, testPhone, testEmail, p)
	}
	return `{"errors": [` + strings.Join(parts, ",") + `]}`
}

func (s *stack) waitForPause(channel domain.Channel) (reason string, left time.Duration) {
	s.Helper()
	testkit.Eventually(s, testWait, "the channel to pause", func() bool {
		return testkit.Query[bool](s, s.db, "SELECT coalesce(paused_until > now(), false) FROM channel_state WHERE channel = $1", channel)
	})
	return testkit.Query[string](s, s.db, "SELECT pause_reason FROM channel_state WHERE channel = $1", channel),
		testkit.Query[time.Duration](s, s.db, "SELECT paused_until - now() FROM channel_state WHERE channel = $1", channel)
}

// skipPause lets the time of a pause pass.
func (s *stack) skipPause(channel domain.Channel) {
	s.Helper()
	testkit.Exec(s, s.db, "UPDATE channel_state SET paused_until = now() WHERE channel = $1", channel)
	if _, err := s.store().WakeChannel(s.Context(), channel); err != nil {
		s.Fatal(err)
	}
}

func (s *stack) requestsOf(channel domain.Channel) (posts []post) {
	for _, p := range s.provider.requests() {
		if p.channel == channel {
			posts = append(posts, p)
		}
	}
	return posts
}

func TestErrors_RetryAfterStopsEveryCampaignOfTheChannel(t *testing.T) {
	t.Parallel()
	s := sendStack(t)
	at := time.Now().Add(12 * time.Second).UTC().Truncate(time.Second)
	s.provider.scenario(domain.SMS, fields{"webhooks": fields{"drop": true}, "responses": []fields{
		{"status": 429, "retry_after": "3"}, {"status": 429, "retry_after": at.Format("Mon, 02 Jan 2006 15:04:05 GMT")},
		{"status": 429, "retry_after": "soon"},
	}})
	ids := []string{s.addCampaign(people{domain.SMS: 5, domain.Email: 5}), s.addCampaign(people{domain.SMS: 5})}
	s.work()
	for _, id := range ids {
		testkit.Eventually(t, testWait, "everybody to be served", func() bool {
			return s.count("campaign_id = $1 AND status <> 'provider_sent'", id) == 0
		})
	}
	posts := s.requestsOf(domain.SMS)
	if len(posts) != 5 {
		t.Fatalf("%d requests", len(posts))
	}
	// A pause ends at a time of day. The clock of a virtual machine may jump there, a monotonic one does not.
	gapBefore := func(i int) time.Duration { return posts[i].at.Round(0).Sub(posts[i-1].at.Round(0)) }
	if gap := gapBefore(1); gap < 3*time.Second {
		t.Errorf("the second request came after %v", gap)
	}
	if early := at.Sub(posts[2].at); early > 0 {
		t.Errorf("the third request came %v before the named time", early)
	}
	if gap := gapBefore(3); gap < 5*time.Second {
		t.Errorf("an unreadable time stopped the channel for %v", gap)
	}
	if email := s.requestsOf(domain.Email); len(email) != 1 || !email[0].at.Before(posts[1].at) {
		t.Error("the other channel waited too")
	}
	if n := s.count("attempts <> 1"); n != 0 {
		t.Errorf("%d people lost an attempt", n)
	}
}

func TestErrors_OutageCostsNobodyAnAttempt(t *testing.T) {
	t.Parallel()
	s := sendStack(t)
	proxy := testkit.NewProxy(t, strings.TrimPrefix(s.provider.URL, "http://"))
	s.provider.URL = "http://" + proxy.Addr // nobody listens yet
	s.provider.scenario(domain.SMS, fields{"webhooks": fields{"drop": true}, "responses": []fields{{"status": 503}, {"status": 503}, {"status": 503, "retry_after": "90"}}})
	s.work()
	id := s.sending(people{domain.SMS: 5})
	next := func(least, most time.Duration) {
		t.Helper()
		if reason, left := s.waitForPause(domain.SMS); reason != "unavailable" || left < least-2*time.Second || left > most {
			t.Errorf("paused by %s for %v, want %v to %v", reason, left, least, most)
		}
		if n := s.count("status = 'pending' AND attempts = 0 AND reason = ''"); n != 5 {
			t.Errorf("%d people still have all attempts", n)
		}
	}
	next(2*time.Second, 3*time.Second)
	proxy.Open(t)
	testkit.Exec(t, s.db, "UPDATE channel_state SET consecutive_failures = 3 WHERE channel = 'sms'")
	s.skipPause(domain.SMS)
	s.provider.waitForRequests(1)
	next(16*time.Second, 20*time.Second)
	testkit.Exec(t, s.db, "UPDATE channel_state SET consecutive_failures = 40 WHERE channel = 'sms'")
	s.skipPause(domain.SMS)
	s.provider.waitForRequests(2)
	next(time.Minute, 75*time.Second)
	testkit.Exec(t, s.db, "UPDATE channel_state SET consecutive_failures = 0 WHERE channel = 'sms'")
	s.skipPause(domain.SMS)
	s.provider.waitForRequests(3)
	next(90*time.Second, 105*time.Second)
	s.skipPause(domain.SMS)
	s.waitForStatus(id, domain.ProviderSent)
	if n := testkit.Query[int](t, s.db, "SELECT consecutive_failures FROM channel_state WHERE channel = 'sms'"); n != 0 || s.count("attempts = 1") != 5 {
		t.Errorf("%d failures are still counted", n)
	}
}

func TestErrors_SeriesOfLostAnswersStopsTheChannel(t *testing.T) {
	t.Parallel()
	s := sendStack(t)
	lost := fields{"status": 500}
	s.provider.scenario(domain.SMS, fields{"webhooks": fields{"drop": true}, "responses": []fields{lost, lost, lost, lost}})
	s.work()
	id := s.sending(people{domain.SMS: 5 * domain.TurnSize})
	for i, least := range []time.Duration{10 * time.Second, 20 * time.Second} {
		s.provider.waitForRequests(3 + i)
		if reason, left := s.waitForPause(domain.SMS); reason != "unavailable" || left < least-2*time.Second || left > least*5/4 {
			t.Errorf("paused by %s for %v, want %v", reason, left, least)
		}
		if n := len(s.requestsOf(domain.SMS)); n != 3+i {
			t.Errorf("%d requests before pause %d", n, i+1)
		}
		s.skipPause(domain.SMS)
	}
	testkit.Eventually(t, testWait, "everybody to be accepted", func() bool {
		s.hurry()
		return s.count("status = 'provider_sent'") == 5*domain.TurnSize
	})
	s.waitForStatus(id, domain.ProviderSent)
	if n := testkit.Query[int](t, s.db, "SELECT consecutive_failures FROM channel_state WHERE channel = 'sms'"); n != 0 {
		t.Errorf("%d failures are still counted", n)
	}
}

func TestErrors_UnreachablePhoneIsTriedThreeTimesMore(t *testing.T) {
	t.Parallel()
	s := sendStack(t)
	s.options.messagesPerPerson = 4
	s.provider.scenario(domain.SMS, fields{"outcomes": []fields{{"error_code": "30003"}}})
	s.provider.scenario(domain.Email, fields{"outcomes": []fields{{"status": "deferred", "error_code": "4.2.1"}}})
	s.work()
	id := s.sending(people{domain.SMS: 3, domain.Email: 3})
	for i, wait := range testRetryWaits {
		testkit.Eventually(t, testWait, "the retry to be planned", func() bool {
			return s.count("channel = 'sms' AND status = 'pending' AND reason = 'retry' AND attempts = $1", i+1) == 3
		})
		if n := s.count("channel = 'sms' AND next_attempt_at BETWEEN now() + $1::interval - interval '10 seconds' AND now() + $1::interval + interval '15 seconds'", wait); n != 3 {
			t.Errorf("%d people wait %v after attempt %d", n, wait, i+1)
		}
		if n := testkit.Query[int](t, s.db, "SELECT count(DISTINCT next_attempt_at) FROM deliveries WHERE channel = 'sms'"); n != 1 {
			t.Errorf("people who failed together come back at %d different times", n)
		}
		if n := len(s.requestsOf(domain.SMS)); n != i+1 {
			t.Errorf("%d requests before retry %d", n, i+1)
		}
		testkit.Exec(t, s.db, "UPDATE deliveries SET next_attempt_at = now() WHERE channel = 'sms'")
		if _, err := s.store().WakeChannel(t.Context(), domain.SMS); err != nil {
			t.Fatal(err)
		}
	}
	testkit.Eventually(t, testWait, "the campaign to complete", func() bool { return s.visitorStatus(id) == "completed" })
	if n := s.count("channel = 'sms' AND status = 'failed' AND reason = 'unreachable' AND attempts = 4"); n != 3 {
		t.Errorf("%d people failed", n)
	}
	// A late email is the provider's business: it was sent once and arrives in the end.
	testkit.Eventually(t, testWait, "the emails", func() bool { return s.count("channel = 'email' AND status = 'delivered' AND attempts = 1") == 3 })
	if n := len(s.requestsOf(domain.Email)); n != 1 {
		t.Errorf("%d email requests", n)
	}
}

func TestErrors_FailingPeopleDoNotSlowDownTheOthers(t *testing.T) {
	t.Parallel()
	s := sendStack(t)
	s.options.messagesPerPerson = 100
	s.options.retryWaits = slices.Repeat([]time.Duration{time.Second}, 8)
	id := s.addCampaign(people{domain.SMS: 900})
	var outcomes []fields
	for _, phone := range testkit.Query[[]string](t, s.db, `SELECT array_agg(phone) FROM (SELECT phone FROM customers c JOIN deliveries d ON d.customer_id = c.id ORDER BY d.id LIMIT 50) p`) {
		outcomes = append(outcomes, fields{"address": phone, "error_code": "30003"})
	}
	s.provider.scenario(domain.SMS, fields{"outcomes": outcomes})
	s.work()
	testkit.Eventually(t, 2*testWait, "the campaign to complete", func() bool { return s.visitorStatus(id) == "completed" })
	if n := s.count("status = 'delivered'"); n != 850 {
		t.Errorf("%d people got it", n)
	}
	seen, waiting, retriesWhileFull, refused := map[string]bool{}, 900, 0, 0
	for i, p := range s.provider.requests() {
		if p.status == http.StatusTooManyRequests {
			refused++ // a jump of the clock may cause it: nobody got a message, so all of them still wait
			continue
		}
		first := 0
		for _, person := range p.to {
			if !seen[person] {
				first++
			}
			seen[person] = true
		}
		if first < min(90, waiting) {
			t.Errorf("turn %d carries %d first messages while %d people wait", i, first, waiting)
		}
		if waiting -= first; waiting > 0 {
			retriesWhileFull += len(p.to) - first
		}
	}
	if retriesWhileFull == 0 && s.missedTurns()+refused == 0 {
		t.Error("no retry had its turn while the channel was full")
	}
}

func TestErrors_CampaignWithOnlyRetriesGetsEveryTenthTurn(t *testing.T) {
	t.Parallel()
	s := sendStack(t, noTimer)
	retrying := s.addCampaign(people{domain.Email: 300})
	testkit.Exec(t, s.db, "UPDATE deliveries SET reason = 'retry', attempts = 1, next_attempt_at = now()")
	testkit.Exec(t, s.db, "UPDATE campaign_stats SET reason = 'retry'")
	const others = 13 // turns of campaigns with first messages
	s.addCampaign(people{domain.Email: 700})
	s.addCampaign(people{domain.Email: 600})
	owners := s.campaignOf()
	if _, err := s.store().WakeChannel(t.Context(), domain.Email); err != nil {
		t.Fatal(err)
	}
	s.work()
	testkit.Eventually(t, testWait, "everybody to be served", func() bool { return s.count("status <> 'provider_sent'") == 0 })
	var turns []int
	served := 0
	for i, p := range s.provider.requests() {
		if owners[p.to[0]] != retrying {
			served++
		} else if served < others {
			turns = append(turns, i)
		}
	}
	// A missed turn counts too, but sends no request.
	missed := s.missedTurns()
	isTooSoon := false
	for i := 1; i < len(turns); i++ {
		isTooSoon = isTooSoon || turns[i]-turns[i-1]+missed < 10
	}
	if isTooSoon || len(turns) == 0 && missed == 0 {
		t.Errorf("the campaign with only retries had turns %v, %d were missed", turns, missed)
	}
}

func TestErrors_FinalResultsAreNotTriedAgain(t *testing.T) {
	t.Parallel()
	s := sendStack(t)
	s.provider.scenario(domain.SMS, fields{"outcomes": []fields{{"error_code": "30006", "times": 1}, {"status": "failed", "error_code": "21610", "times": 1}}})
	s.provider.scenario(domain.Email, fields{"outcomes": []fields{{"error_code": "5.1.1", "times": 1}, {"status": "spamreport", "times": 1}}})
	s.work()
	id := s.sending(people{domain.SMS: 3, domain.Email: 3})
	closed := func(channel domain.Channel) []int64 {
		return testkit.Query[[]int64](t, s.db, `SELECT coalesce(array_agg(k.customer_id), '{}') FROM customer_consents k
			JOIN deliveries d USING (customer_id, channel) WHERE NOT k.allowed AND k.channel = $1`, channel)
	}
	testkit.Eventually(t, testWait, "all results", func() bool {
		return s.count("status IN ('failed', 'skipped', 'delivered')") == 6 && len(closed(domain.Email)) == 1 && s.visitorStatus(id) == "completed"
	})
	for want, n := range map[string]int{
		"sms failed landline": 1, "sms skipped consent_revoked": 1, "sms delivered ": 1,
		"email failed mailbox_not_found": 1, "email delivered ": 2,
	} {
		if got := s.count("channel || ' ' || status || ' ' || reason = $1", want); got != n {
			t.Errorf("%d times %q, want %d", got, want, n)
		}
	}
	stopped := testkit.Query[int64](t, s.db, "SELECT customer_id FROM deliveries WHERE status = 'skipped'")
	if got := closed(domain.SMS); !slices.Equal(got, []int64{stopped}) {
		t.Errorf("sms consents closed for %v, want %d", got, stopped)
	}
	complained := closed(domain.Email)
	if s.count("customer_id = $1 AND channel = 'email' AND status = 'delivered'", complained[0]) != 1 {
		t.Error("a complaint took the delivery back")
	}
	// Each of them closes one channel only. The seed says what the other one was before.
	if n := testkit.Query[int](t, s.db, "SELECT count(*) FROM customer_consents WHERE NOT allowed AND updated_at > now() - interval '5 minutes'"); n != 2 {
		t.Errorf("%d consents were closed", n)
	}
	if n := len(s.provider.requests()); n != 2 {
		t.Errorf("%d requests", n)
	}
}

func TestErrors_StopOutlivesTheConsentToggler(t *testing.T) {
	t.Parallel()
	s, _ := acceptedStack(t, people{domain.SMS: 100, domain.Email: 100})
	toggler := delivery.NewToggler(s.store())
	var closed []string
	for len(closed) < 2 { // ten random customers a round
		if err := s.store().ToggleConsents(t.Context(), 500, time.Hour); err != nil {
			t.Fatal(err)
		}
		closed = testkit.Query[[]string](t, s.db, `SELECT coalesce(array_agg(d.id::text ORDER BY d.channel), '{}') FROM (SELECT DISTINCT ON (d.channel) d.id, d.channel
			FROM deliveries d JOIN customer_consents k USING (customer_id, channel) WHERE NOT k.allowed ORDER BY d.channel) d`)
	}
	email, sms := s.rows("id = $1", closed[0])[0], s.rows("id = $1", closed[1])[0]
	s.work()
	s.webhook(domain.SMS, toJSON(t, []fields{resultEvent("stop", sms, "failed", "21610")}), time.Now())
	s.webhook(domain.Email, toJSON(t, []fields{resultEvent("read", email, "delivered", ""), resultEvent("spam", email, "spamreport", "")}), time.Now())
	testkit.Eventually(t, testWait, "the events to be done", func() bool {
		return testkit.Query[int](t, s.db, "SELECT count(*) FROM webhook_events WHERE processed_at IS NOT NULL") == 3
	})
	for _, plan := range s.plannedReverts() {
		if err := toggler.Revert(t.Context(), plan.Changes); err != nil {
			t.Fatal(err)
		}
	}
	if n := testkit.Query[int](t, s.db, `SELECT count(*) FROM customer_consents k JOIN deliveries d USING (customer_id, channel)
		WHERE d.id = ANY($1::uuid[]) AND NOT k.allowed`, closed); n != 2 {
		t.Errorf("%d of 2 consents stayed closed", n)
	}
	if n := testkit.Query[int](t, s.db, "SELECT count(*) FROM customer_consents k JOIN deliveries d USING (customer_id, channel) WHERE NOT k.allowed"); n != 2 {
		t.Errorf("%d consents are closed, the toggler should have opened the others", n)
	}
}

func TestErrors_ThreeRefusedPeopleDoNotStopTheOthers(t *testing.T) {
	t.Parallel()
	s := sendStack(t)
	s.provider.scenario(domain.SMS, fields{"webhooks": fields{"drop": true}, "responses": []fields{{"status": 400, "body": refusal(0, 17, 99)}}})
	s.work()
	s.sending(people{domain.SMS: 100})
	testkit.Eventually(t, testWait, "the others to be served", func() bool { return s.count("status = 'provider_sent'") == 97 })
	posts := s.provider.requests()
	want := []string{posts[0].to[0], posts[0].to[17], posts[0].to[99]}
	if n := s.count("status = 'failed' AND reason = 'recipient_rejected' AND attempts = 0 AND id = ANY($1::uuid[])", want); n != 3 || len(posts) != 2 {
		t.Errorf("%d of the three failed after %d requests", n, len(posts))
	}
	s.leavesNoAddress()
}

// leavesNoAddress looks for the address of refusal wherever an error could have carried it.
func (s *stack) leavesNoAddress() {
	s.Helper()
	jobs := testkit.Query[string](s, s.db, "SELECT coalesce(string_agg(j::text, ' '), '') FROM river.river_job j")
	for name, text := range map[string]string{"logs": s.logged.String(), "jobs": jobs} {
		if strings.Contains(text, "5551112233") || strings.Contains(text, testEmail) {
			s.Errorf("the %s contain an address", name)
		}
	}
}

func TestErrors_UnclearRefusalStopsTheChannelOnly(t *testing.T) {
	t.Parallel()
	s := sendStack(t)
	refusals := []struct {
		reason string
		answer fields
	}{
		{"unavailable", fields{"status": 400, "body": refusal(1, 5)}}, // there is no sixth person
		{"unavailable", fields{"status": 400, "body": "<html>" + testPhone + "</html>"}},
		{"unavailable", fields{"status": 302}},
		{"unavailable", fields{"status": 404, "body": refusal(1)}},
		{"auth", fields{"status": 401}},
		{"auth", fields{"status": 403}},
	}
	answers := make([]fields, len(refusals))
	for i, r := range refusals {
		answers[i] = r.answer
	}
	s.provider.scenario(domain.SMS, fields{"webhooks": fields{"drop": true}, "responses": answers})
	s.work()
	id := s.sending(people{domain.SMS: 5})
	for i, r := range refusals {
		s.provider.waitForRequests(i + 1)
		if reason, left := s.waitForPause(domain.SMS); reason != r.reason || left < 50*time.Second || left > 75*time.Second {
			t.Errorf("answer %d: paused by %s for %v", i, reason, left)
		}
		if n := s.count("status = 'pending' AND attempts = 0"); n != 5 {
			t.Errorf("answer %d: %d people still have all attempts", i, n)
		}
		if got := testkit.Query[string](t, s.db, "SELECT status FROM campaign_channels"); got != "sending" {
			t.Errorf("answer %d: the channel is %s", i, got)
		}
		s.skipPause(domain.SMS)
	}
	s.waitForStatus(id, domain.ProviderSent)
	s.leavesNoAddress()
}

func TestErrors_RefusedRequestCancelsOneChannelOfOneCampaign(t *testing.T) {
	t.Parallel()
	s := sendStack(t)
	const body = `{"errors": [{"code": 21617, "message": "too long", "context": ""}, {"code": 21614, "message": "no", "context": "$.to[0].address"}]}`
	s.provider.scenario(domain.SMS, fields{"webhooks": fields{"drop": true}, "responses": []fields{{"status": 400, "body": body}}})
	refused, other := s.addCampaign(people{domain.SMS: 250, domain.Email: 5}), s.addCampaign(people{domain.SMS: 5})
	testkit.Exec(t, s.db, "UPDATE campaign_channels SET last_served_at = now() + interval '1 hour' WHERE campaign_id = $1", other)
	s.work()
	testkit.Eventually(t, testWait, "the refused channel to end", func() bool {
		return testkit.Query[string](t, s.db, "SELECT status || ' ' || coalesce(cancel_reason, '') FROM campaign_channels WHERE campaign_id = $1 AND channel = 'sms'", refused) == "cancelled request_rejected"
	})
	s.waitForStatus(other, domain.ProviderSent)
	testkit.Eventually(t, testWait, "the other channel", func() bool { return s.count("campaign_id = $1 AND status = 'provider_sent'", refused) == 5 })
	if n := s.count("campaign_id = $1 AND channel = 'sms' AND status = 'skipped' AND reason = 'cancelled'", refused); n != 250 {
		t.Errorf("%d people skipped", n)
	}
	if n := len(s.requestsOf(domain.SMS)); n != 2 {
		t.Errorf("%d sms requests", n)
	}
}

func TestErrors_BatchOfUnknownErrorsStopsTheChannelBeforeTheFirstDelivery(t *testing.T) {
	t.Parallel()
	for name, isReached := range map[string]bool{"nobody reached": false, "somebody reached": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := sendStack(t)
			outcomes := []fields{{"status": "failed", "error_code": "99999"}}
			if isReached {
				outcomes = append([]fields{{"status": "delivered", "times": 100}}, outcomes...)
			}
			s.provider.scenario(domain.SMS, fields{"outcomes": outcomes})
			s.work()
			id := s.sending(people{domain.SMS: 350})
			if isReached {
				testkit.Eventually(t, testWait, "the campaign to complete", func() bool { return s.visitorStatus(id) == "completed" })
				if testkit.Query[bool](t, s.db, "SELECT paused_until IS NOT NULL FROM channel_state WHERE channel = 'sms'") {
					t.Error("the channel was paused")
				}
				return
			}
			if reason, left := s.waitForPause(domain.SMS); reason != "unavailable" || left < 50*time.Second {
				t.Errorf("paused by %s for %v", reason, left)
			}
			if s.count("status = 'failed' AND reason = 'unrecognized_error'") < 100 || s.count("status = 'pending'") < 100 {
				t.Error("the pause came too late or took people with it")
			}
			if got := testkit.Query[string](t, s.db, "SELECT status FROM campaign_channels"); got != "sending" {
				t.Errorf("the channel is %s", got)
			}
		})
	}
}

func TestErrors_UnclearAnswerIsNotSentAgain(t *testing.T) {
	t.Parallel()
	s := sendStack(t)
	s.provider.scenario(domain.SMS, fields{"webhooks": fields{"drop": true}, "responses": []fields{{"status": 408}, {"status": 500}}})
	s.work()
	ids := []string{s.sending(people{domain.SMS: 5}), s.sending(people{domain.SMS: 5}), s.sending(people{domain.SMS: 5})}
	s.provider.waitForRequests(3)
	testkit.Eventually(t, testWait, "all answers", func() bool { return s.count("status IN ('pending', 'sending')") == 0 })
	seen := map[string]bool{}
	for _, p := range s.provider.requests()[:3] {
		seen[s.campaignOf()[p.to[0]]] = true
	}
	if len(seen) != len(ids) || s.count("status = 'unknown' AND attempts = 0 AND next_check_at > now()") != 10 {
		t.Errorf("%d campaigns asked, %d people unclear", len(seen), s.count("status = 'unknown'"))
	}
}

func TestErrors_PeopleExpireADayAfterTheLaunch(t *testing.T) {
	t.Parallel()
	s := sendStack(t)
	s.pause(domain.Channels[:]...)
	old, recent := s.addCampaign(people{domain.SMS: 5200, domain.Email: 5}), s.addCampaign(people{domain.SMS: 5})
	testkit.Exec(t, s.db, "UPDATE campaigns SET launched_at = now() - CASE WHEN id = $1 THEN interval '24 hours 1 minute' ELSE interval '23 hours' END", old)
	// Whoever waits for a retry is counted apart, and expires all the same.
	testkit.Exec(t, s.db, `UPDATE deliveries SET reason = 'retry', next_attempt_at = now() + interval '10 minutes', attempts = 1
		WHERE id IN (SELECT id FROM deliveries WHERE campaign_id = $1 AND channel = 'sms' LIMIT 200)`, old)
	testkit.Exec(t, s.db, "UPDATE campaign_stats SET count = count - 200 WHERE campaign_id = $1 AND channel = 'sms'", old)
	testkit.Exec(t, s.db, `INSERT INTO campaign_stats (campaign_id, channel, status, reason, count)
		VALUES ($1, 'sms', 'pending', 'retry', 200)`, old)
	if err := s.results().Reconcile(t.Context()); err != nil {
		t.Fatal(err)
	}
	if n := s.count("campaign_id = $1 AND status = 'failed' AND reason = 'expired'", old); n != 5205 || s.visitorStatus(old) != "completed" {
		t.Errorf("%d people expired, the campaign is %s", n, s.visitorStatus(old))
	}
	if n := s.count("campaign_id = $1 AND status = 'pending'", recent); n != 5 {
		t.Errorf("%d people of the recent campaign wait", n)
	}
	if _, err := s.store().WakeChannel(t.Context(), domain.SMS); err != nil { // the recent campaign needs its job
		t.Fatal(err)
	}
}

func TestErrors_ScreenShowsWhenTheNextRetryComes(t *testing.T) {
	t.Parallel()
	s, v, draft := draftStack(t)
	s.provider.scenario(domain.SMS, fields{"outcomes": []fields{{"error_code": "30003"}}})
	s.work()
	v.mustLaunch(draft)
	testkit.Eventually(t, testWait, "only retries to be left", func() bool {
		return s.count("status = 'sending' OR status = 'pending' AND next_attempt_at IS NULL") == 0 &&
			s.count("channel = 'sms' AND status = 'provider_sent'") == 0 &&
			s.count("channel = 'sms' AND status = 'pending' AND reason = 'retry'") > 0
	})
	first := testkit.Query[time.Time](t, s.db, "SELECT min(next_attempt_at) FROM deliveries WHERE channel = 'sms'")
	got := v.campaign(draft.ID)
	if at := got.delivery(domain.SMS).NextRetryAt; at == nil || !at.Equal(first) {
		t.Errorf("the screen says %v, the first retry is at %v", at, first)
	}
	if at := got.delivery(domain.Email).NextRetryAt; at != nil {
		t.Errorf("nobody waits by email, the screen says %v", at)
	}
	isListedAsDone := func() bool {
		return strings.Contains(v.get("/campaigns", http.StatusOK), `"first_attempts_done":true`)
	}
	if !isListedAsDone() {
		t.Error("the history does not say that the main sending is over")
	}
	const waiting = "UPDATE campaign_stats SET count = count + $1 WHERE channel = 'sms' AND status = 'pending' AND reason = ''"
	testkit.Exec(t, s.db, waiting, 1)
	if isListedAsDone() {
		t.Error("the main sending is over while somebody waits for a first message")
	}
	testkit.Exec(t, s.db, waiting, -1)
}

func TestErrors_ScreenShowsWhyAChannelWaits(t *testing.T) {
	t.Parallel()
	s, v, draft := draftStack(t)
	s.provider.scenario(domain.SMS, fields{"webhooks": fields{"drop": true}, "responses": []fields{{"status": 401}, {"status": 401}}})
	s.work()
	v.mustLaunch(draft)
	s.provider.waitForRequests(1)
	s.waitForPause(domain.SMS)
	first := v.campaign(draft.ID).delivery(domain.SMS).Wait
	if first == nil || first.Reason != "auth" || !first.Until.After(time.Now()) {
		t.Fatalf("%+v", first)
	}
	if email := v.campaign(draft.ID).delivery(domain.Email).Wait; email != nil {
		t.Errorf("email waits for %s", email.Reason)
	}
	asked := len(s.requestsOf(domain.SMS))
	s.skipPause(domain.SMS)
	testkit.Eventually(t, testWait, "the second try", func() bool { return len(s.requestsOf(domain.SMS)) > asked })
	s.waitForPause(domain.SMS)
	if second := v.campaign(draft.ID).delivery(domain.SMS).Wait; second == nil || !second.Until.After(time.Now().Add(30*time.Second)) {
		t.Errorf("the second refusal does not pause the channel for a minute: %+v", second)
	}
	s.skipPause(domain.SMS)
	testkit.Eventually(t, testWait, "everybody to be served", func() bool { return s.count("status IN ('pending', 'sending')") == 0 })
	if wait := v.campaign(draft.ID).delivery(domain.SMS).Wait; wait != nil {
		t.Errorf("a finished channel waits for %s", wait.Reason)
	}
}
