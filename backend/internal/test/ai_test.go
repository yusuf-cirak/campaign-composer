package test

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"go.uber.org/zap"

	"smart-campaign-composer/internal/application/composer"
	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/infrastructure/llm"
	"smart-campaign-composer/internal/test/testkit"
)

// liveAI is the real client in front of a fake provider.
func liveAI(t *testing.T, log *zap.Logger, reply func(n int, body string) testkit.ClaudeReply) (*llm.Live, *testkit.Claude) {
	t.Helper()
	server := testkit.NewClaude(t, reply)
	ai, err := llm.NewLive(context.Background(), llm.LiveOptions{
		Key: "test-key", Model: "claude-opus-5-6", BaseURL: server.URL, Log: log,
		Policy: domain.ContentPolicy{AllowedDomains: []string{"magaza.example"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(ai.Close)
	return ai, server
}

func (s *stack) budget() (reserved, spent float64) {
	s.Helper()
	const read = "SELECT coalesce(sum(reserved_usd), 0)::float8, coalesce(sum(spent_usd), 0)::float8 FROM ai_budget"
	if err := s.db.QueryRow(s.Context(), read).Scan(&reserved, &spent); err != nil {
		s.Fatal(err)
	}
	return reserved, spent
}

func TestLiveMode_FreeTextBecomesADraftAndItsPriceIsKept(t *testing.T) {
	t.Parallel()
	log, logged := memoryLog()
	texts := toJSON(t, composer.ContentAnswer{SMSText: &composer.Examples[0].SMS, Email: &composer.Examples[0].Email})
	ai, server := liveAI(t, log, func(n int, _ string) testkit.ClaudeReply {
		switch n {
		case 1:
			return testkit.ClaudeReply{Status: http.StatusTooManyRequests, RetryAfter: "2"}
		case 2:
			return testkit.ClaudeReply{Text: toJSON(t, composer.Examples[0].Answer)}
		default:
			return testkit.ClaudeReply{Text: texts}
		}
	})
	s := newStack(t, stackOptions{template: testkit.Seeded, ai: ai, isLive: true, log: log})
	const words = "İstanbul'da sepetini unutanlara özelgizlikelime ile yüzde 15 indirim duyur"
	begin := time.Now()
	got := s.visitor().create(words)
	if got.Status != "ready" || got.text(domain.SMS) == "" || got.text(domain.Email) == "" || got.Audience.Unique == 0 {
		t.Fatalf("%s", toJSON(t, got))
	}
	if took := time.Since(begin); len(server.Requests()) != 3 || took < 2*time.Second {
		t.Errorf("%d requests in %v, want a repeat after 2s and the texts", len(server.Requests()), took)
	}
	if strings.Contains(server.Requests()[2], "özelgizlikelime") {
		t.Error("the content call got the marketer's request")
	}

	const price = (testkit.ClaudeInput*4 + testkit.ClaudeOutput*20) / 1e6
	calls := testkit.Query[int](t, s.db, `SELECT count(*) FROM ai_calls WHERE model = 'claude-opus-5-6' AND input_tokens = $1
		AND output_tokens = $2 AND cost_usd = $3::float8::numeric(12, 6)`, testkit.ClaudeInput, testkit.ClaudeOutput, price)
	if reserved, spent := s.budget(); calls != 2 || reserved != 0 || spent != 2*price {
		t.Errorf("%d priced calls, %v reserved, %v spent", calls, reserved, spent)
	}
	for _, secret := range []string{"özelgizlikelime", "secret provider text", "test-key"} {
		if strings.Contains(logged.String(), secret) {
			t.Errorf("the logs hold %q", secret)
		}
	}
}

func TestLiveMode_FailuresAreRepeatedAtMostOnce(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		reply    testkit.ClaudeReply
		requests int
		isPaid   bool
	}{
		"503 twice":         {testkit.ClaudeReply{Status: http.StatusServiceUnavailable}, 2, false},
		"broken connection": {testkit.ClaudeReply{Text: toJSON(t, composer.Examples[0].Answer), IsCut: true}, 1, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ai, server := liveAI(t, zap.NewNop(), func(int, string) testkit.ClaudeReply { return tt.reply })
			s := newStack(t, stackOptions{template: testkit.Empty, ai: ai, isLive: true})
			got := s.visitor().create("Herkese kahve")
			if got.Status != "failed" || got.Failure.Code != "provider_unavailable" || len(server.Requests()) != tt.requests {
				t.Errorf("%s after %d requests", toJSON(t, got), len(server.Requests()))
			}
			if reserved, spent := s.budget(); reserved != 0 || (spent > 0) != tt.isPaid {
				t.Errorf("%v reserved, %v spent", reserved, spent)
			}
		})
	}
}

// pricedAI costs exactly what was set aside for it.
type pricedAI struct{ *scriptedAI }

func (pricedAI) MostUSD(composer.Call) float64 { return 0.001 }

func TestBudget_ParallelCampaignsStopAtTheLimit(t *testing.T) {
	t.Parallel()
	const campaigns, affordable = 20, 3
	waiting := toJSON(t, ruleAnswer(t, func(a *composer.RuleAnswer) { a.Unsupported = []string{"hava durumu"} })) // no text call follows
	ai := pricedAI{&scriptedAI{answer: answers(waiting)}}
	s := newStack(t, stackOptions{template: testkit.Empty, ai: ai})
	testkit.Exec(t, s.db, "INSERT INTO ai_budget (day, spent_usd) VALUES ((now() AT TIME ZONE 'UTC')::date, $1)", testBudget-affordable*0.001)
	v := s.visitor()
	results := make(chan state, campaigns)
	for range campaigns {
		go func() { results <- v.create(composer.Examples[0].Prompt) }()
	}
	exhausted := 0
	var failed state
	for range campaigns {
		if got := <-results; got.Status == "failed" && got.Failure.Code == "budget_exhausted" {
			exhausted, failed = exhausted+1, got
		}
	}
	if n := len(ai.kinds()); n != affordable || exhausted != campaigns-affordable {
		t.Errorf("%d calls and %d refusals, want %d calls", n, exhausted, affordable)
	}
	if reserved, spent := s.budget(); reserved != 0 || spent > testBudget {
		t.Errorf("%v reserved, %v spent", reserved, spent)
	}
	// The next day has its own money, so the same campaign can be tried again.
	testkit.Exec(t, s.db, "UPDATE ai_budget SET day = day - 1")
	v.post("/campaigns/"+failed.ID+"/generations/"+failed.Generation.ID+"/retry", "", fields{"run": failed.Generation.Run}, http.StatusOK)
	if got := v.settled(failed.ID); got.Status != "ready" {
		t.Errorf("%s", toJSON(t, got))
	}
}

func TestBudget_ReservationsOfDeadCallsEndWithTheDay(t *testing.T) {
	t.Parallel()
	s := newStack(t, stackOptions{template: testkit.Empty, noWorker: true})
	store, stop, err := openStore(t.Context(), s.db.URL, zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	reserve := func() int {
		var wg sync.WaitGroup
		granted := make(chan bool, 20)
		for range cap(granted) {
			wg.Go(func() {
				_, isGranted, err := store.ReserveBudget(t.Context(), 1, testBudget)
				if err != nil {
					t.Error(err)
				}
				granted <- isGranted
			})
		}
		wg.Wait()
		close(granted)
		n := 0
		for isGranted := range granted {
			if isGranted {
				n++
			}
		}
		return n
	}
	// Nobody settles these: their processes died, and their calls may have been paid.
	if n := reserve(); n != testBudget {
		t.Errorf("%d of 20 parallel dollars were granted, want %v", n, testBudget)
	}
	if n := reserve(); n != 0 {
		t.Errorf("%d more dollars were granted on the same day", n)
	}
	testkit.Exec(t, s.db, "UPDATE ai_budget SET day = day - 1")
	if n := reserve(); n != testBudget {
		t.Errorf("%d dollars were granted on the next day", n)
	}
	if _, isGranted, err := store.ReserveBudget(t.Context(), testBudget+1, testBudget); isGranted || err != nil {
		t.Errorf("a call above the whole limit: %v %v", isGranted, err)
	}
}

func TestLimits_CountOnlyRequestsThatMayStartTheAI(t *testing.T) {
	t.Parallel()
	const perOwner, perIP = 4, 6
	s := newStack(t, stackOptions{template: testkit.Seeded, ownerLimit: perOwner, ipLimit: perIP})
	from := func(ip string) *visitor {
		v := s.visitor()
		v.header = http.Header{"X-Real-Ip": {ip}}
		return v
	}
	limited := func(v *visitor, r reply) {
		t.Helper()
		v.refused(r, http.StatusTooManyRequests, "rate_limited")
		if wait := r.header.Get("Retry-After"); wait == "" || wait == "0" {
			t.Errorf("Retry-After is %q", wait)
		}
	}
	v := from("10.0.0.1")
	got := v.create(composer.Examples[0].Prompt)
	retry := "/campaigns/" + got.ID + "/generations/" + got.Generation.ID + "/retry"
	for range perOwner - 1 { // creating was the first; a refused retry counts as well
		v.refused(v.send(http.MethodPost, retry, "", fields{"run": got.Generation.Run}), http.StatusConflict, "stale_version")
	}
	limited(v, v.send(http.MethodPost, retry, "", fields{"run": 1}))
	limited(v, v.send(http.MethodPost, "/campaigns/"+got.ID+"/content/sms/revise", newKey(), fields{"version": got.Version, "instruction": "x"}))

	got = v.patch(got.ID, "/content/sms", fields{"version": got.Version, "text": "Elle"}, http.StatusOK)
	if got.text(domain.SMS) != "Elle" {
		t.Errorf("%+v", got)
	}
	v.get("/campaigns", http.StatusOK)

	// Dropping the cookie or inventing X-Forwarded-For does not help: the address is used up.
	other := from("10.0.0.1")
	other.header["X-Forwarded-For"] = []string{"203.0.113.9"}
	limited(other, other.send(http.MethodPost, "/campaigns", newKey(), prompt(composer.Examples[0].Prompt)))
	from("10.0.0.2").create(composer.Examples[0].Prompt)
}
