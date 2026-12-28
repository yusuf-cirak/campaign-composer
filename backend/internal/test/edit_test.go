package test

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	"smart-campaign-composer/internal/application/composer"
	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/test/testkit"
)

type fields = map[string]any

func (v *visitor) patch(id, path string, body any, status int) state {
	v.Helper()
	got := v.expect(v.send(http.MethodPatch, "/campaigns/"+id+path, "", body), status)
	if status != http.StatusOK {
		return state{}
	}
	return parse(v, got)
}

// refused expects an error code.
func (v *visitor) refused(r reply, status int, code string) {
	v.Helper()
	if got := v.expect(r, status); got != `{"code":"`+code+`"}` {
		v.Errorf("got %s, want %s", got, code)
	}
}

func (s state) channel(name domain.Channel) (enabled bool, content map[string]any) {
	for _, c := range s.Channels {
		if c.Channel == name {
			return c.Enabled, c.Content
		}
	}
	return false, nil
}

func (s state) text(channel domain.Channel) string {
	_, content := s.channel(channel)
	if channel == domain.SMS {
		text, _ := content["text"].(string)
		return text
	}
	subject, _ := content["subject"].(string)
	return subject
}

func TestEdit_ManualTextNeedsNoAI(t *testing.T) {
	t.Parallel()
	ai := &scriptedAI{}
	s := newStack(t, stackOptions{template: testkit.Seeded, ai: ai})
	v := s.visitor()
	was := v.create(composer.Examples[0].Prompt)
	calls := len(ai.kinds())

	got := v.patch(was.ID, "/content/sms", fields{"version": was.Version, "text": "Elle: evil.example"}, http.StatusOK)
	if got.text(domain.SMS) != "Elle: evil.example" || got.text(domain.Email) != was.text(domain.Email) || got.Version != was.Version+1 {
		t.Errorf("%+v", got)
	}
	if !strings.Contains(toJSON(t, got.Channels), "link_not_allowed") {
		t.Errorf("a text written by hand is not checked: %+v", got.Channels)
	}
	email := fields{"version": got.Version, "subject": "Yeni konu", "heading": "Merhaba", "paragraphs": []string{"Bir"}, "button_text": "Bak"}
	if got = v.patch(was.ID, "/content/email", email, http.StatusOK); got.text(domain.Email) != "Yeni konu" {
		t.Errorf("%+v", got)
	}
	for name, body := range map[string]struct {
		path string
		body fields
	}{
		"no text":         {"/content/sms", fields{"version": got.Version}},
		"unknown field":   {"/content/sms", fields{"version": got.Version, "text": "a", "opt_out_text": ""}},
		"huge text":       {"/content/sms", fields{"version": got.Version, "text": strings.Repeat("a", 5001)}},
		"unknown channel": {"/content/push", fields{"version": got.Version, "text": "a"}},
		"no paragraphs":   {"/content/email", fields{"version": got.Version, "subject": "", "heading": "", "button_text": ""}},
		"no channels":     {"/channels", fields{"version": got.Version}},
		"channel twice":   {"/channels", fields{"version": got.Version, "channels": []string{"sms", "sms"}}},
		"no switch":       {"/audience", fields{"version": got.Version}},
	} {
		if r := v.send(http.MethodPatch, "/campaigns/"+was.ID+body.path, "", body.body); r.status != http.StatusBadRequest {
			t.Errorf("%s: %+v", name, r)
		}
	}
	v.refused(v.send(http.MethodPatch, "/campaigns/"+was.ID+"/content/sms", "", fields{"version": was.Version, "text": "a"}),
		http.StatusConflict, "stale_version")
	if n := len(ai.kinds()); n != calls {
		t.Errorf("editing by hand made %d ai calls", n-calls)
	}
}

func TestEdit_SwitchesNeverCallTheAI(t *testing.T) {
	t.Parallel()
	ai := &scriptedAI{}
	s := newStack(t, stackOptions{template: testkit.Seeded, ai: ai})
	v := s.visitor()
	first := v.create(composer.Examples[1].Prompt) // SMS only
	if isOpen, content := first.channel(domain.Email); isOpen || content != nil || first.text(domain.SMS) == "" {
		t.Fatalf("%+v", first)
	}
	calls := len(ai.kinds())
	both := v.patch(first.ID, "/channels", fields{"version": first.Version, "channels": []string{"email", "sms"}}, http.StatusOK)
	if isOpen, content := both.channel(domain.Email); !isOpen || content != nil || both.Audience.Unique <= first.Audience.Unique {
		t.Errorf("after opening email: %+v", both)
	}
	none := v.patch(first.ID, "/channels", fields{"version": both.Version, "channels": []string{}}, http.StatusOK)
	if none.Audience.Unique != 0 || none.text(domain.SMS) != first.text(domain.SMS) {
		t.Errorf("after closing both: %+v", none)
	}
	back := v.patch(first.ID, "/channels", fields{"version": none.Version, "channels": []string{"sms", "email"}}, http.StatusOK)
	if back.text(domain.SMS) != first.text(domain.SMS) || back.Audience.Unique != both.Audience.Unique {
		t.Errorf("after opening both again: %+v", back)
	}
	if n := len(ai.kinds()); n != calls {
		t.Fatalf("the switches made %d ai calls", n-calls)
	}

	v.post("/campaigns/"+first.ID+"/content/generate", newKey(), fields{"version": back.Version}, http.StatusOK)
	got := v.settled(first.ID)
	if got.text(domain.Email) == "" || got.text(domain.SMS) != first.text(domain.SMS) {
		t.Errorf("after asking for the missing text: %+v", got)
	}
	if n := len(ai.kinds()); n != calls+1 || len(ai.calls[n-1].Channels) != 1 || ai.calls[n-1].Channels[0] != domain.Email {
		t.Errorf("calls: %+v", ai.calls)
	}
}

func TestEdit_BlockedAddressesCanBeIncluded(t *testing.T) {
	t.Parallel()
	ai := &scriptedAI{}
	s := newStack(t, stackOptions{template: testkit.Seeded, ai: ai})
	v := s.visitor()
	was := v.create(composer.Examples[0].Prompt)
	calls := len(ai.kinds())
	testkit.Exec(t, s.db, `INSERT INTO address_blocks (customer_id, channel, address_hash, reason, provider_code, campaign_id, blocked_at)
		SELECT id, 'sms', sha256(convert_to(phone, 'UTF8')), 'landline', 'x', $1, now() FROM customers`, was.ID)
	closed := v.patch(was.ID, "/audience", fields{"version": was.Version, "include_blocked": false}, http.StatusOK)
	open := v.patch(was.ID, "/audience", fields{"version": closed.Version, "include_blocked": true}, http.StatusOK)
	if closed.recipients(domain.SMS) != 0 || open.recipients(domain.SMS) != was.recipients(domain.SMS) {
		t.Errorf("sms: %d closed, %d included, %d before", closed.recipients(domain.SMS), open.recipients(domain.SMS), was.recipients(domain.SMS))
	}
	if n := len(ai.kinds()); n != calls {
		t.Errorf("the switch made %d ai calls", n-calls)
	}
}

func TestRevise_TextChangesOnlyItsChannel(t *testing.T) {
	t.Parallel()
	ai := &scriptedAI{}
	s := newStack(t, stackOptions{template: testkit.Seeded, ai: ai})
	v := s.visitor()
	was, other := v.create(composer.Examples[0].Prompt), v.create(composer.Examples[0].Prompt)
	calls := len(ai.kinds())
	path, key := "/campaigns/"+was.ID+"/content/sms/revise", newKey()
	body := fields{"version": was.Version, "instruction": composer.SMSInstructions[0]}
	v.post(path, key, body, http.StatusOK)
	got := v.settled(was.ID)
	if got.text(domain.SMS) == was.text(domain.SMS) || got.text(domain.Email) != was.text(domain.Email) {
		t.Errorf("%+v", got)
	}
	// The same key finds its result, even with the old version.
	if again := parse(t, v.post(path, key, body, http.StatusOK)); again.Version != got.Version || len(ai.kinds()) != calls+1 {
		t.Errorf("version %d after %d calls", again.Version, len(ai.kinds())-calls)
	}
	// A new key works again, even with the same words.
	body["version"] = got.Version
	v.post(path, newKey(), body, http.StatusOK)
	if got = v.settled(was.ID); len(ai.kinds()) != calls+2 {
		t.Errorf("%d calls, want 2", len(ai.kinds())-calls)
	}
	body["version"] = got.Version
	v.refused(v.send(http.MethodPost, "/campaigns/"+was.ID+"/content/email/revise", key,
		fields{"version": got.Version, "instruction": composer.EmailInstructions[0]}), http.StatusConflict, "invalid_key")
	v.refused(v.send(http.MethodPost, "/campaigns/"+other.ID+"/content/sms/revise", key, fields{"version": other.Version, "instruction": composer.SMSInstructions[0]}),
		http.StatusConflict, "invalid_key")
	if len(ai.kinds()) != calls+2 {
		t.Errorf("a refused key reached the ai")
	}
}

func TestRevise_AudienceKeepsTheTexts(t *testing.T) {
	t.Parallel()
	revised := toJSON(t, ruleAnswer(t, func(a *composer.RuleAnswer) {
		a.Rule.All = a.Rule.All[:1]
		ten := 10
		a.Brief.DiscountPercent = &ten
		a.Unsupported = []string{"hava durumu"}
	}))
	ai := &scriptedAI{}
	ai.answer = func(_ context.Context, _ int, call composer.Call) (string, error) {
		switch call.Kind {
		case domain.RuleGeneration:
			return toJSON(t, ruleAnswer(t, func(a *composer.RuleAnswer) { a.Unsupported = []string{"trafik"} })), nil
		case domain.AudienceRevision:
			return revised, nil
		default:
			return toJSON(t, composer.ContentAnswer{SMSText: &composer.Examples[0].SMS, Email: &composer.Examples[0].Email}), nil
		}
	}
	s := newStack(t, stackOptions{template: testkit.Seeded, ai: ai})
	v := s.visitor()
	was := v.create(composer.Examples[0].Prompt)
	v.post("/campaigns/"+was.ID+"/acknowledge-unsupported", newKey(), fields{"version": was.Version}, http.StatusOK)
	was = v.settled(was.ID)
	if strings.Contains(toJSON(t, was.Channels), "discount_changed") {
		t.Fatalf("%+v", was.Channels)
	}
	v.post("/campaigns/"+was.ID+"/audience/revise", newKey(), fields{"version": was.Version, "instruction": composer.AudienceInstructions[0].Text}, http.StatusOK)
	got := v.settled(was.ID)
	if got.Audience.Unique <= was.Audience.Unique || got.text(domain.SMS) != was.text(domain.SMS) || got.text(domain.Email) != was.text(domain.Email) {
		t.Errorf("%+v", got)
	}
	if got.Audience.Acknowledged || len(got.Audience.Unsupported) != 1 {
		t.Errorf("the approval of the old conditions stays: %+v", got.Audience)
	}
	if !strings.Contains(toJSON(t, got.Channels), "discount_changed") {
		t.Errorf("the texts still promise the old discount without a warning: %+v", got.Channels)
	}
}

func TestRevise_AudienceThatGainsPeopleGetsItsTexts(t *testing.T) {
	t.Parallel()
	nobody := slices.IndexFunc(composer.Examples, func(e composer.Example) bool { return e.Title == "Kimsenin uymadığı kitle" })
	ai := &scriptedAI{}
	ai.answer = func(_ context.Context, _ int, call composer.Call) (string, error) {
		switch call.Kind {
		case domain.RuleGeneration:
			return toJSON(t, composer.Examples[nobody].Answer), nil
		case domain.AudienceRevision:
			return toJSON(t, composer.Examples[0].Answer), nil
		default:
			return toJSON(t, composer.ContentAnswer{SMSText: &composer.Examples[0].SMS, Email: &composer.Examples[0].Email}), nil
		}
	}
	s := newStack(t, stackOptions{template: testkit.Seeded, ai: ai})
	v := s.visitor()
	was := v.create(composer.Examples[0].Prompt)
	if was.Audience == nil || was.Audience.Unique != 0 || was.text(domain.SMS) != "" {
		t.Fatalf("%s", toJSON(t, was))
	}
	v.post("/campaigns/"+was.ID+"/audience/revise", newKey(), fields{"version": was.Version, "instruction": composer.AudienceInstructions[0].Text}, http.StatusOK)
	testkit.Eventually(t, testWait, "the texts", func() bool { return v.settled(was.ID).text(domain.SMS) != "" })
}

func TestRevise_FailureChangesNothing(t *testing.T) {
	t.Parallel()
	ai := &scriptedAI{}
	ai.answer = func(_ context.Context, _ int, call composer.Call) (string, error) {
		switch call.Kind {
		case domain.RuleGeneration:
			return toJSON(t, composer.Examples[0].Answer), nil
		case domain.ContentGeneration:
			return toJSON(t, composer.ContentAnswer{SMSText: &composer.Examples[0].SMS, Email: &composer.Examples[0].Email}), nil
		default:
			return "", &composer.LLMError{Code: domain.AIUnavailable}
		}
	}
	s := newStack(t, stackOptions{template: testkit.Seeded, ai: ai})
	v := s.visitor()
	was := v.create(composer.Examples[0].Prompt)
	for path, instruction := range map[string]string{
		"/audience/revise": composer.AudienceInstructions[0].Text, "/content/email/revise": composer.EmailInstructions[0],
	} {
		v.post("/campaigns/"+was.ID+path, newKey(), fields{"version": v.campaign(was.ID).Version, "instruction": instruction}, http.StatusOK)
		got := v.settled(was.ID)
		if got.Status != "ready" || got.Generation.Status != "failed" || toJSON(t, got.Audience) != toJSON(t, was.Audience) ||
			toJSON(t, got.Channels) != toJSON(t, was.Channels) {
			t.Errorf("%s: %s, before: %s", path, toJSON(t, got), toJSON(t, was))
		}
	}
}

func TestRevise_LocksEverythingElse(t *testing.T) {
	t.Parallel()
	started, release := make(chan struct{}, 10), make(chan struct{})
	ai := &scriptedAI{}
	ai.answer = func(_ context.Context, _ int, call composer.Call) (string, error) {
		switch call.Kind {
		case domain.RuleGeneration:
			return toJSON(t, composer.Examples[0].Answer), nil
		case domain.ContentGeneration:
			return toJSON(t, composer.ContentAnswer{SMSText: &composer.Examples[0].SMS, Email: &composer.Examples[0].Email}), nil
		default:
			started <- struct{}{}
			<-release
			return toJSON(t, composer.ContentAnswer{SMSText: &composer.Examples[0].SMS2}), nil
		}
	}
	s := newStack(t, stackOptions{template: testkit.Seeded, ai: ai})
	v := s.visitor()
	was := v.create(composer.Examples[0].Prompt)
	path, key := "/campaigns/"+was.ID, newKey()
	body := fields{"version": was.Version, "instruction": composer.SMSInstructions[0]}
	v.post(path+"/content/sms/revise", key, body, http.StatusOK)
	<-started
	now := v.campaign(was.ID).Version
	body["version"] = now
	for _, r := range []reply{
		v.send(http.MethodPost, path+"/content/sms/revise", newKey(), body),
		v.send(http.MethodPost, path+"/content/generate", newKey(), fields{"version": now}),
		v.send(http.MethodPatch, path+"/content/sms", "", fields{"version": now, "text": "a"}),
		v.send(http.MethodPatch, path+"/channels", "", fields{"version": now, "channels": []string{"sms"}}),
		v.send(http.MethodPatch, path+"/audience", "", fields{"version": now, "include_blocked": true}),
	} {
		v.refused(r, http.StatusConflict, "generation_in_progress")
	}
	if got := parse(t, v.post(path+"/content/sms/revise", key, body, http.StatusOK)); got.Generation.ID != key || got.Generation.Status != "running" {
		t.Errorf("%+v", got.Generation)
	}
	if n := len(ai.kinds()); n != 3 {
		t.Errorf("%d ai calls, want 3", n)
	}

	// The job disappears while the AI still writes. The lock opens once no answer can come any more, and a
	// text that comes even later is dropped.
	testkit.Exec(t, s.db, "UPDATE river.river_job SET state = 'cancelled', finalized_at = now() WHERE kind = 'ai.generate' AND finalized_at IS NULL")
	store, stop, err := openStore(t.Context(), s.db.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	generator := composer.NewGenerator(store, nil, nil, 0, s.log)
	if err := generator.ReleaseOrphans(t.Context()); err != nil {
		t.Fatal(err)
	}
	if now := v.campaign(was.ID); now.Generation.Status != "running" {
		t.Fatalf("a call that may still answer was ended: %+v", now.Generation)
	}
	s.passTime()
	if err := generator.ReleaseOrphans(t.Context()); err != nil {
		t.Fatal(err)
	}
	got := v.campaign(was.ID)
	if got.Generation.Status != "failed" || *got.Generation.Error != "interrupted" {
		t.Fatalf("%+v", got.Generation)
	}
	close(release)
	testkit.Eventually(t, testWait, "the late answer to be dropped", func() bool { return strings.Contains(s.logged.String(), "late ai result dropped") })
	if after := v.campaign(was.ID); after.Version != got.Version || after.text(domain.SMS) != was.text(domain.SMS) {
		t.Errorf("%+v", after)
	}
}

// Without any job the running worker finds the locked campaign by itself.
func TestRevise_WorkerOpensAnOrphanedLock(t *testing.T) {
	t.Parallel()
	ai := newHeldAI(t)
	s := newStack(t, stackOptions{template: testkit.Empty, noWorker: true})
	v := s.visitor()
	id := v.startCampaign()
	testkit.Exec(t, s.db, "DELETE FROM river.river_job")
	s.startWorker(ai)
	if got := v.settled(id); got.Status != "failed" || got.Failure == nil || got.Failure.Code != "interrupted" {
		t.Errorf("%+v", got)
	}
	if n := ai.calls.Load(); n != 0 {
		t.Errorf("%d ai calls", n)
	}
}

func TestEdit_LostRaceNamesTheReason(t *testing.T) {
	t.Parallel()
	s := newStack(t, stackOptions{template: testkit.Seeded})
	v := s.visitor()
	for name, tt := range map[string]struct{ change, code string }{
		"another edit":     {"version = version + 1", "stale_version"},
		"a generation":     {"generation_id = (SELECT id FROM ai_calls WHERE campaign_id = campaigns.id LIMIT 1)", "generation_in_progress"},
		"a rejection":      {"status = 'rejected', rejection_reason = 'x'", "not_editable"},
		"the launch":       {"status = 'queued', launched_at = now()", "already_launched"},
		"launch and edits": {"status = 'queued', launched_at = now(), version = version + 5", "already_launched"},
	} {
		got := v.create(composer.Examples[0].Prompt)
		winner, err := s.db.Begin(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := winner.Exec(t.Context(), "UPDATE campaigns SET "+tt.change+" WHERE id = $1", got.ID); err != nil {
			t.Fatal(err)
		}
		loser := make(chan reply, 1)
		go func() {
			loser <- v.send(http.MethodPatch, "/campaigns/"+got.ID+"/content/sms", "", fields{"version": got.Version, "text": "kaybeden"})
		}()
		s.waitForBlocked()
		if err := winner.Commit(t.Context()); err != nil {
			t.Fatal(err)
		}
		if r := <-loser; r.status != http.StatusConflict || r.body != `{"code":"`+tt.code+`"}` {
			t.Errorf("%s: %+v, want %s", name, r, tt.code)
		}
		if text := testkit.Query[string](t, s.db, "SELECT sms_text FROM campaigns WHERE id = $1", got.ID); text != got.text(domain.SMS) {
			t.Errorf("%s: the loser wrote %q", name, text)
		}
	}
}

func TestRevise_TestModeKnowsItsInstructions(t *testing.T) {
	t.Parallel()
	s := newStack(t, stackOptions{template: testkit.Seeded})
	v := s.visitor()
	got := v.create(composer.Examples[0].Prompt)
	revise := func(path, instruction string) reply {
		return v.send(http.MethodPost, "/campaigns/"+got.ID+path+"/revise", newKey(), fields{"version": v.campaign(got.ID).Version, "instruction": instruction})
	}
	cards := map[string][]string{
		"/audience":      {composer.AudienceInstructions[0].Text, composer.AudienceInstructions[1].Text},
		"/content/sms":   composer.SMSInstructions,
		"/content/email": composer.EmailInstructions,
	}
	for path, instructions := range cards {
		if len(instructions) != 2 {
			t.Errorf("%s has %d instructions", path, len(instructions))
		}
		for _, instruction := range instructions {
			v.expect(revise(path, instruction), http.StatusOK)
			if after := v.settled(got.ID); after.Generation.Status != "succeeded" {
				t.Errorf("%s %q: %+v", path, instruction, after.Generation)
			}
		}
	}
	rows := func() int { return testkit.Query[int](t, s.db, "SELECT count(*) FROM ai_calls") }
	was := rows()
	for path := range cards {
		v.refused(revise(path, "Şiir yaz"), http.StatusUnprocessableEntity, "test_mode_example_only")
	}
	testkit.Exec(t, s.db, "UPDATE campaigns SET prompt = 'Herkese kahve', sms_text = NULL")
	now := v.campaign(got.ID).Version
	v.refused(v.send(http.MethodPost, "/campaigns/"+got.ID+"/content/generate", newKey(), fields{"version": now}),
		http.StatusUnprocessableEntity, "test_mode_example_only")
	v.refused(revise("/content/email", composer.EmailInstructions[0]), http.StatusUnprocessableEntity, "test_mode_example_only")
	if n := rows(); n != was {
		t.Errorf("%d generations were created by refused requests", n-was)
	}
}
