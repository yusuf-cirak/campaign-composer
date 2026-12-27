package test

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"smart-campaign-composer/internal/application/composer"
	"smart-campaign-composer/internal/application/delivery"
	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/infrastructure/postgres"
	"smart-campaign-composer/internal/test/testkit"
)

func (v *visitor) launch(c state) reply {
	return v.send(http.MethodPost, "/campaigns/"+c.ID+"/launch", "", fields{"version": c.Version})
}

func (v *visitor) mustLaunch(c state) state {
	v.Helper()
	return parse(v, v.expect(v.launch(c), http.StatusOK))
}

// reaches waits for a campaign status.
func (v *visitor) reaches(id, status string) state {
	v.Helper()
	var s state
	testkit.Eventually(v, testWait, "the campaign to be "+status, func() bool {
		s = v.campaign(id)
		return s.Status == status
	})
	return s
}

func (s *stack) store() *postgres.DB {
	s.Helper()
	store, stop, err := openStore(s.Context(), s.db.URL)
	if err != nil {
		s.Fatal(err)
	}
	s.Cleanup(stop)
	return store
}

func campaignID(t testing.TB, id string) domain.CampaignID {
	t.Helper()
	parsed, err := domain.ParseCampaignID(id)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

// hold keeps rows or tables locked until release.
func (s *stack) hold(sql string, args ...any) (release func()) {
	s.Helper()
	lock, err := s.db.Begin(s.Context())
	if err != nil {
		s.Fatal(err)
	}
	s.Cleanup(func() { _ = lock.Rollback(context.Background()) })
	if _, err := lock.Exec(s.Context(), sql, args...); err != nil {
		s.Fatal(err)
	}
	return func() {
		s.Helper()
		if err := lock.Rollback(s.Context()); err != nil {
			s.Fatal(err)
		}
	}
}

// draftStack has one campaign that is ready for the launch, and no worker any more.
func draftStack(t *testing.T) (*stack, *visitor, state) {
	t.Helper()
	s := newStack(t, stackOptions{template: testkit.Seeded, noWorker: true})
	stop := s.work()
	v := s.visitor()
	draft := v.create(composer.Examples[0].Prompt)
	stop()
	return s, v, draft
}

func TestLaunch_TwentyRequestsLaunchOnce(t *testing.T) {
	t.Parallel()
	s, v, draft := draftStack(t)
	replies := make([]reply, 20)
	var wg sync.WaitGroup
	for i := range replies {
		wg.Go(func() { replies[i] = v.launch(draft) })
	}
	wg.Wait()
	launched := 0
	for _, r := range replies {
		if r.status == http.StatusOK {
			launched++
			continue
		}
		v.refused(r, http.StatusConflict, "already_launched")
	}
	jobs := testkit.Query[int](t, s.db, "SELECT count(*) FROM river.river_job WHERE kind = 'recipients.prepare'")
	if launched != 1 || jobs != 1 {
		t.Errorf("%d launches and %d jobs, want one of each", launched, jobs)
	}
}

func TestLaunch_RefusesAnUnfinishedCampaign(t *testing.T) {
	t.Parallel()
	s, v, draft := draftStack(t)
	reset := testkit.Query[string](t, s.db, "SELECT sms_text FROM campaigns")
	for name, change := range map[string]string{
		"text too long":        "sms_text = repeat('a', 200)",
		"no text":              "email_content = NULL",
		"condition not agreed": `unsupported = '["hava durumu"]'`,
		"nobody by sms":        "recipient_counts = jsonb_set(recipient_counts, '{channels,sms,recipients}', '0')",
		"no channel":           "channels = '{}'",
	} {
		copied := newKey()
		testkit.Exec(t, s.db, `INSERT INTO campaigns (id, owner_id, prompt, status, version, brief, rule, channels, recipient_counts, sms_text, email_content)
			SELECT $1, owner_id, prompt, status, version, brief, rule, channels, recipient_counts, $2, email_content FROM campaigns WHERE id = $3`, copied, reset, draft.ID)
		testkit.Exec(t, s.db, "UPDATE campaigns SET "+change+" WHERE id = $1", copied)
		t.Log(name)
		v.refused(v.launch(state{ID: copied, Version: draft.Version}), http.StatusUnprocessableEntity, "not_launchable")
	}
	v.refused(v.launch(state{ID: draft.ID, Version: draft.Version - 1}), http.StatusConflict, "stale_version")
	if n := testkit.Query[int](t, s.db, "SELECT count(*) FROM river.river_job WHERE kind = 'recipients.prepare'"); n != 0 {
		t.Errorf("%d jobs", n)
	}
	v.mustLaunch(draft)
}

func TestPrepare_WritesTheAudienceOnceAWorkerIsThere(t *testing.T) {
	t.Parallel()
	s, v, draft := draftStack(t)
	testkit.Exec(t, s.db, `INSERT INTO address_blocks (customer_id, channel, address_hash, reason, provider_code, campaign_id, blocked_at)
		SELECT c.id, 'sms', sha256(convert_to(c.phone, 'UTF8')), 'landline', '30006', $1, now() FROM customers c`, draft.ID)
	testkit.Exec(t, s.db, "DELETE FROM address_blocks WHERE customer_id % 2 = 0")
	draft = v.patch(draft.ID, "/audience", fields{"version": draft.Version, "include_blocked": false}, http.StatusOK)

	if got := v.mustLaunch(draft); got.Status != "queued" || got.delivery(domain.SMS).Target != 0 {
		t.Errorf("%+v", got)
	}
	s.pause(domain.Channels[:]...)
	s.work()
	got := v.reaches(draft.ID, "sending")
	for _, channel := range domain.Channels {
		rows := testkit.Query[int64](t, s.db, "SELECT count(*) FROM deliveries WHERE channel = $1 AND status = 'pending'", channel)
		d := got.delivery(channel)
		if rows == 0 || d.Status != "sending" || d.Target != rows || d.Counts["pending"] != rows || rows != draft.recipients(channel) {
			t.Errorf("%s: %d rows for %+v, the draft showed %d", channel, rows, d, draft.recipients(channel))
		}
	}
	people := testkit.Query[int64](t, s.db, "SELECT count(DISTINCT customer_id) FROM deliveries")
	stored := testkit.Query[int64](t, s.db, "SELECT unique_recipient_count FROM campaigns WHERE expanded_at IS NOT NULL")
	if people != stored || got.Audience.Unique != people {
		t.Errorf("%d people, stored %d, shown %d", people, stored, got.Audience.Unique)
	}
	if n := testkit.Query[int](t, s.db, `SELECT count(*) FROM deliveries d WHERE NOT EXISTS (SELECT 1 FROM customer_consents k
		WHERE k.customer_id = d.customer_id AND k.channel = d.channel AND k.allowed)
		OR EXISTS (SELECT 1 FROM address_blocks a WHERE a.customer_id = d.customer_id AND a.channel = d.channel)`); n != 0 {
		t.Errorf("%d deliveries without consent or with a closed address", n)
	}
	if !strings.Contains(v.get("/campaigns", http.StatusOK), `"target":`) {
		t.Error("the history does not show the target")
	}
}

func TestPrepare_CopiesOfTheJobWriteOnce(t *testing.T) {
	t.Parallel()
	s, v, draft := draftStack(t)
	v.mustLaunch(draft)
	core, logs := observer.New(zap.InfoLevel)
	preparer, id := delivery.NewPreparer(s.store(), zap.New(core)), campaignID(t, draft.ID)
	prepared := func() int { return logs.FilterField(zap.String("event", "recipients_prepared")).Len() } // channels
	release := s.hold("SELECT 1 FROM campaigns WHERE id = $1 FOR UPDATE", draft.ID)
	done := make(chan error, 2)
	for range cap(done) {
		go func() { done <- preparer.PrepareRecipients(t.Context(), id) }()
	}
	s.waitForBlockedSessions(2)
	release()
	if err := errors.Join(<-done, <-done); err != nil {
		t.Error(err)
	}
	if n := prepared(); n != 2 {
		t.Errorf("the copies wrote %d channels, want one of them both channels", n)
	}
	rows := testkit.Query[int](t, s.db, "SELECT count(*) FROM deliveries")
	if err := preparer.PrepareRecipients(t.Context(), id); err != nil || prepared() != 2 {
		t.Errorf("a third run left %d channels, %v", prepared(), err)
	}
	if again := testkit.Query[int](t, s.db, "SELECT count(*) FROM deliveries"); again != rows || rows == 0 {
		t.Errorf("%d deliveries became %d", rows, again)
	}
	s.checkCounters()
}

// checkCounters compares the counters and the target with the rows.
func (s *stack) checkCounters() {
	s.Helper()
	if n := testkit.Query[int](s, s.db, `SELECT count(*) FROM
		(SELECT campaign_id, channel, status, reason, count(*) AS n FROM deliveries GROUP BY 1, 2, 3, 4) d
		FULL JOIN (SELECT * FROM campaign_stats WHERE count > 0) c USING (campaign_id, channel, status, reason)
		WHERE d.n IS DISTINCT FROM c.count`); n != 0 {
		s.Errorf("%d counters differ from the deliveries", n)
	}
	if n := testkit.Query[int](s, s.db, `SELECT count(*) FROM campaign_channels c WHERE target_count <>
		(SELECT count(*) FROM deliveries d WHERE d.campaign_id = c.campaign_id AND d.channel = c.channel)`); n != 0 {
		s.Errorf("%d targets differ from the deliveries", n)
	}
}

func TestPrepare_KilledHalfwayLeavesNothingAndStartsAgain(t *testing.T) {
	t.Parallel()
	s, v, draft := draftStack(t)
	v.mustLaunch(draft)
	release := s.hold("LOCK TABLE campaign_stats IN SHARE MODE") // the deliveries are written before the counters
	kill := s.startWorker(newHeldAI(t))
	s.waitForBlocked()
	kill()
	release()
	testkit.Eventually(t, testWait, "the killed worker's session to end", func() bool {
		return testkit.Query[int](t, s.db, `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database()
			AND state LIKE 'idle in transaction%' OR cardinality(pg_blocking_pids(pid)) > 0 AND datname = current_database()`) == 0
	})
	for _, table := range []string{"deliveries", "campaign_channels", "campaign_stats"} {
		if n := testkit.Query[int](t, s.db, "SELECT count(*) FROM "+table); n != 0 {
			t.Errorf("%d rows in %s after the kill", n, table)
		}
	}
	if got := v.campaign(draft.ID); got.Status != "queued" {
		t.Errorf("%+v", got)
	}
	// Five minutes is the job's own time limit; River looks for stuck jobs every 30 seconds.
	testkit.Exec(t, s.db, "UPDATE river.river_job SET attempted_at = now() - interval '5 minutes 1 second' WHERE state = 'running'")
	s.pause(domain.Channels[:]...)
	s.work()
	got := v.reaches(draft.ID, "sending")
	if got.delivery(domain.SMS).Target != draft.recipients(domain.SMS) || got.delivery(domain.Email).Target != draft.recipients(domain.Email) {
		t.Errorf("%+v, the draft had %+v", got.Channels, draft.Channels)
	}
	s.checkCounters()
}

func TestPrepare_ChannelsWithoutPeopleAreComplete(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		leave  []domain.Channel
		status string
	}{
		"one channel": {[]domain.Channel{domain.SMS}, "sending"},
		"both":        {domain.Channels[:], "completed"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, v, draft := draftStack(t)
			v.mustLaunch(draft)
			testkit.Exec(t, s.db, "UPDATE customer_consents SET allowed = false WHERE channel = ANY($1)", tt.leave)
			s.pause(domain.Channels[:]...)
			s.work()
			got := v.reaches(draft.ID, tt.status)
			for _, channel := range tt.leave {
				if d := got.delivery(channel); d.Status != "completed" || d.Target != 0 {
					t.Errorf("%s: %+v", channel, d)
				}
			}
			if !slices.Contains(tt.leave, domain.Email) && got.delivery(domain.Email).Target != draft.recipients(domain.Email) {
				t.Errorf("email: %+v", got.delivery(domain.Email))
			}
			hasEnded := testkit.Query[bool](t, s.db, "SELECT finished_at IS NOT NULL FROM campaigns")
			if hasEnded != (tt.status == "completed") {
				t.Errorf("finished: %v", hasEnded)
			}
		})
	}
}

func TestPrepare_GivesUpAfterFiveAttempts(t *testing.T) {
	t.Parallel()
	for name, job := range map[string]string{
		"errors":               "state = 'available', attempt = 4",
		"killed while working": "state = 'running', attempt = 5, attempted_at = now() - interval '10 minutes', attempted_by = '{gone}'",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ai := &scriptedAI{}
			s := newStack(t, stackOptions{template: testkit.Seeded, ai: ai, noWorker: true})
			stop := s.work()
			v := s.visitor()
			draft := v.create(composer.Examples[0].Prompt)
			stop()
			testkit.Exec(t, s.db, "UPDATE ai_calls SET status = 'failed', error = 'refused' WHERE kind = 'content'")
			v.mustLaunch(draft)
			if n := testkit.Query[int](t, s.db, "SELECT max_attempts FROM river.river_job WHERE kind = 'recipients.prepare'"); n != 5 {
				t.Errorf("%d attempts", n)
			}
			testkit.Exec(t, s.db, "ALTER TABLE deliveries ADD CONSTRAINT broken CHECK (false) NOT VALID")
			testkit.Exec(t, s.db, "UPDATE river.river_job SET "+job+" WHERE kind = 'recipients.prepare'")
			s.work()
			testkit.Eventually(t, testWait, "the job to give up", func() bool {
				return testkit.Query[string](t, s.db, "SELECT state::text FROM river.river_job WHERE kind = 'recipients.prepare'") == "discarded"
			})
			if err := delivery.NewPreparer(s.store(), s.log).FailAbandoned(t.Context()); err != nil { // runs every minute
				t.Fatal(err)
			}
			got := v.campaign(draft.ID)
			if got.Status != "failed" || got.Failure.Stage != "expansion" || got.Failure.Code != "expansion_failed" {
				t.Fatalf("%+v", got)
			}
			calls := len(ai.kinds())
			v.refused(v.send(http.MethodPost, "/campaigns/"+got.ID+"/generations/"+got.Generation.ID+"/retry", "",
				fields{"run": got.Generation.Run}), http.StatusConflict, "not_editable")
			v.refused(v.launch(got), http.StatusConflict, "not_editable")
			if n := len(ai.kinds()); n != calls {
				t.Errorf("%d new ai calls", n-calls)
			}
		})
	}
}

func TestLaunch_AndAGenerationNeverBothStart(t *testing.T) {
	t.Parallel()
	s, v, draft := draftStack(t)
	release := s.hold("SELECT 1 FROM campaigns WHERE id = $1 FOR UPDATE", draft.ID)
	launch, revise := make(chan reply, 1), make(chan reply, 1)
	go func() { launch <- v.launch(draft) }()
	go func() {
		revise <- v.send(http.MethodPost, "/campaigns/"+draft.ID+"/content/sms/revise", newKey(),
			fields{"version": draft.Version, "instruction": composer.SMSInstructions[0]})
	}()
	s.waitForBlockedSessions(2)
	release()
	a, b := <-launch, <-revise
	if a.status == http.StatusOK {
		v.refused(b, http.StatusConflict, "already_launched")
	} else {
		v.refused(a, http.StatusConflict, "generation_in_progress")
		v.expect(b, http.StatusOK)
	}
	jobs := testkit.Query[int](t, s.db, "SELECT count(*) FROM river.river_job WHERE finalized_at IS NULL AND kind IN ('recipients.prepare', 'ai.generate')")
	if jobs != 1 {
		t.Errorf("%d jobs, want 1", jobs)
	}
}

func TestLaunch_ClosesEveryChange(t *testing.T) {
	t.Parallel()
	s, v, draft := draftStack(t)
	v.mustLaunch(draft)
	row := func() string {
		return testkit.Query[string](t, s.db, "SELECT row(rule, sms_text, email_content, channels, include_blocked, version, prompt)::text FROM campaigns")
	}
	was, path := row(), "/campaigns/"+draft.ID
	for status, change := range map[string]string{
		"queued":    "status = 'queued'",
		"sending":   "status = 'sending', expanded_at = now()",
		"completed": "status = 'completed', expanded_at = now()",
		"failed":    "status = 'failed', failure_stage = 'expansion', failure_code = 'expansion_failed'",
	} {
		testkit.Exec(t, s.db, "UPDATE campaigns SET status = 'queued', failure_stage = NULL, failure_code = NULL")
		testkit.Exec(t, s.db, "UPDATE campaigns SET "+change)
		version := v.campaign(draft.ID).Version
		instruction := fields{"version": version, "instruction": composer.SMSInstructions[0]}
		code := "already_launched"
		if status == "failed" {
			code = "not_editable"
		}
		for _, r := range []reply{
			v.send(http.MethodPatch, path+"/content/sms", "", fields{"version": version, "text": "a"}),
			v.send(http.MethodPatch, path+"/content/email", "", fields{"version": version, "subject": "a", "heading": "a", "paragraphs": []string{"a"}, "button_text": "a"}),
			v.send(http.MethodPatch, path+"/channels", "", fields{"version": version, "channels": []string{"sms"}}),
			v.send(http.MethodPatch, path+"/audience", "", fields{"version": version, "include_blocked": true}),
			v.send(http.MethodPost, path+"/content/sms/revise", newKey(), instruction),
			v.send(http.MethodPost, path+"/audience/revise", newKey(), fields{"version": version, "instruction": composer.AudienceInstructions[0].Text}),
			v.send(http.MethodPost, path+"/content/generate", newKey(), fields{"version": version}),
			v.send(http.MethodPost, path+"/acknowledge-unsupported", newKey(), fields{"version": version}),
			v.launch(state{ID: draft.ID, Version: version}),
		} {
			v.refused(r, http.StatusConflict, code)
		}
		// The key that created the campaign only shows it again.
		if got := parse(t, v.post("/campaigns", draft.ID, prompt(composer.Examples[0].Prompt), http.StatusOK)); got.Status != status {
			t.Errorf("%+v", got)
		}
	}
	if now := row(); now != was {
		t.Errorf("the campaign changed from %s to %s", was, now)
	}
	if n := testkit.Query[int](t, s.db, "SELECT count(*) FROM river.river_job WHERE kind = 'recipients.prepare'"); n != 1 {
		t.Errorf("%d preparations", n)
	}
}

// The measured time goes to ADR 0028.
func TestPrepare_TenThousandCustomers(t *testing.T) {
	s, v, draft := draftStack(t)
	v.mustLaunch(draft)
	begin := time.Now()
	err := delivery.NewPreparer(s.store(), s.log).PrepareRecipients(t.Context(), campaignID(t, draft.ID))
	took := time.Since(begin)
	if n := testkit.Query[int](t, s.db, "SELECT count(*) FROM campaign_channels"); err != nil || n != 2 {
		t.Fatalf("%d channels, %v", n, err)
	}
	rows := testkit.Query[int](t, s.db, "SELECT count(*) FROM deliveries")
	t.Logf("%d deliveries from 10,000 customers in %v", rows, took)
	if took > 10*time.Second {
		t.Errorf("took %v", took)
	}
}
