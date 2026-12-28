package test

import (
	"slices"
	"strings"
	"testing"

	"go.uber.org/zap"

	"smart-campaign-composer/internal/application/composer"
	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/infrastructure/llm"
	"smart-campaign-composer/internal/test/testkit"
)

func ruleOrTexts(t *testing.T, e composer.Example) func(int, string) testkit.ClaudeReply {
	rule := toJSON(t, e.Answer)
	texts := toJSON(t, composer.ContentAnswer{SMSText: &e.SMS, Email: &e.Email})
	return func(_ int, body string) testkit.ClaudeReply {
		if strings.Contains(body, "is_campaign") {
			return testkit.ClaudeReply{Text: rule}
		}
		return testkit.ClaudeReply{Text: texts}
	}
}

// Both AI clients work in one worker. A scenario run costs nothing in live mode, and the real key never
// reaches its AI.
func TestScenarioAI_LiveModeKeepsRunsAwayFromTheRealAI(t *testing.T) {
	t.Parallel()
	usual, real := liveAI(t, zap.NewNop(), ruleOrTexts(t, composer.Examples[0]))
	free := testkit.NewClaude(t, ruleOrTexts(t, composer.Scenario))
	scenario, err := llm.NewScenario(t.Context(), free.URL, testPolicy, zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(scenario.Close)
	s := newStack(t, stackOptions{template: testkit.Seeded, isLive: true, ai: llm.Router{Usual: usual, Scenario: scenario}})
	v := s.visitor()

	run := v.create(composer.Scenario.Prompt)
	if run.Status != "ready" || run.text(domain.SMS) == "" || run.text(domain.Email) == "" {
		t.Fatalf("%s", toJSON(t, run))
	}
	if sms, email := run.recipients(domain.SMS), run.recipients(domain.Email); sms != 3000 || email != 5000 {
		t.Errorf("%d sms and %d email, want 3000 and 5000", sms, email)
	}
	if reserved, spent := s.budget(); len(real.Requests()) != 0 || reserved != 0 || spent != 0 {
		t.Errorf("a run made %d real requests, reserved %v and spent %v", len(real.Requests()), reserved, spent)
	}
	if keys := free.Keys(); len(keys) != 2 || slices.Contains(keys, "test-key") {
		t.Errorf("the run's ai saw the keys %q", keys)
	}
	if rows := testkit.Query[int](t, s.db, "SELECT count(*) FROM ai_calls WHERE model = 'scenario' AND cost_usd = 0"); rows != 2 {
		t.Errorf("%d free calls, want 2", rows)
	}

	v.create("İstanbul'da sepetini unutanlara indirim duyur")
	if _, spent := s.budget(); len(real.Requests()) != 2 || len(free.Requests()) != 2 || spent == 0 {
		t.Errorf("another campaign made %d real and %d free requests", len(real.Requests()), len(free.Requests())-2)
	}
}

// Test mode without the runner's address answers a run too, and lists its text nowhere.
func TestScenarioAI_TestModeAcceptsTheTextButDoesNotOfferIt(t *testing.T) {
	t.Parallel()
	s := newStack(t, stackOptions{template: testkit.Seeded, ai: llm.Router{Usual: llm.Mock{}, Scenario: llm.Mock{}}})
	v := s.visitor()
	if meta := v.get("/meta", 200); strings.Contains(meta, composer.Scenario.Title) {
		t.Error("the screen offers the text of scenario runs")
	}
	if run := v.create(composer.Scenario.Prompt); run.Status != "ready" || run.text(domain.SMS) == "" {
		t.Errorf("%s", toJSON(t, run))
	}
	if other := v.create(composer.Examples[0].Prompt); other.text(domain.SMS) == "" || other.recipients(domain.SMS) == 3000 {
		t.Errorf("%s", toJSON(t, other))
	}
}
