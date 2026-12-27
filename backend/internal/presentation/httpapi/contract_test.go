package httpapi

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"flag"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.uber.org/zap"

	"smart-campaign-composer/internal/application/campaign"
	"smart-campaign-composer/internal/application/composer"
	"smart-campaign-composer/internal/domain"
)

var update = flag.Bool("update", false, "write the response examples that the web tests read")

const examples = "../../contract/testdata/api"

// The web tests send exactly these bodies (D60). Reading and writing one back finds a field that only
// one side knows.
func TestContract_RequestExamples(t *testing.T) {
	known := map[string]func([]byte) (any, error){
		"cancel":                  reads[cancelRequest],
		"create":                  reads[createRequest],
		"acknowledge-unsupported": reads[versionRequest],
		"content-generate":        reads[versionRequest],
		"audience-revise":         reads[instructionRequest],
		"content-revise":          reads[instructionRequest],
		"retry":                   reads[retryRequest],
		"audience":                reads[audienceRequest],
		"channels":                reads[channelsRequest],
		"content-email":           reads[emailRequest],
		"content-sms":             reads[smsRequest],
		"launch":                  reads[versionRequest],
	}
	files, err := filepath.Glob(examples + "/requests/*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("no examples: %v", err)
	}
	for _, file := range files {
		name := strings.TrimSuffix(filepath.Base(file), ".json")
		t.Run(name, func(t *testing.T) {
			read, isKnown := known[name]
			if !isKnown {
				t.Fatal("no route reads this example")
			}
			raw, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			body, err := read(raw)
			if err != nil {
				t.Fatal(err)
			}
			if got, want := canonical(t, body), canonical(t, jsontext.Value(raw)); got != want {
				t.Errorf("go reads %s, the example is %s", got, want)
			}
		})
	}
}

func reads[T any](raw []byte) (any, error) {
	var body T
	return body, func() error {
		err := json.Unmarshal(raw, &body, json.RejectUnknownMembers(true))
		return err
	}()
}

func canonical(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	value := jsontext.Value(raw)
	if err := value.Canonicalize(); err != nil {
		t.Fatal(err)
	}
	return string(value)
}

func TestContract_ResponseExamples(t *testing.T) {
	s := &server{Options{
		Log: zap.NewNop(), ButtonURL: "https://magaza.example/sepet",
		Policy: domain.ContentPolicy{AllowedDomains: []string{"magaza.example"}},
	}}
	meta := func(isLive bool) any {
		response, err := New(Options{Log: zap.NewNop(), IsLiveMode: isLive}).Test(httptest.NewRequest(http.MethodGet, "/api/meta", nil))
		if err != nil {
			t.Fatal(err)
		}
		var body jsontext.Value
		if err := json.UnmarshalRead(response.Body, &body); err != nil {
			t.Fatal(err)
		}
		return body
	}
	responses := map[string]any{
		"meta-test":      meta(false),
		"meta-live":      meta(true),
		"error-conflict": errorBody{Code: domain.ErrStaleVersion.Code},
		"error-internal": errorBody{Code: "internal", TraceID: "4bf92f3577b34da6a3ce929d0e0e4736"},
	}
	for name, snapshot := range snapshots(t) {
		responses["campaign-"+name] = s.view(snapshot)
	}
	target := int64(3000)
	responses["campaigns"] = summaries([]campaign.Summary{
		{
			ID: testID(1), Prompt: "Sepet indirimi", Status: domain.CampaignSending, CreatedAt: testTime,
			Channels: []campaign.ChannelTarget{{Channel: domain.SMS, Target: &target}}, FirstAttemptsDone: true,
		},
		{
			ID: testID(2), Prompt: "Yaz indirimi", Status: domain.CampaignReady, CreatedAt: testTime,
			Channels: []campaign.ChannelTarget{{Channel: domain.SMS}, {Channel: domain.Email}},
		},
		{ID: testID(3), Prompt: "Hava nasıl?", Status: domain.CampaignRejected, CreatedAt: testTime},
	})

	for name, response := range responses {
		t.Run(name, func(t *testing.T) {
			raw, err := json.Marshal(response, jsontext.Multiline(true), jsontext.WithIndent("  "))
			if err != nil {
				t.Fatal(err)
			}
			raw = append(raw, '\n')
			file := filepath.Join(examples, "responses", name+".json")
			if *update {
				if err := os.WriteFile(file, raw, 0o600); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(raw, bytes.ReplaceAll(want, []byte("\r\n"), []byte("\n"))) {
				t.Errorf("the response has changed; check the web schema, then run this test with -update\n%s", raw)
			}
		})
	}
	files, err := filepath.Glob(examples + "/responses/*.json")
	if err != nil || len(files) != len(responses) {
		t.Errorf("%d example files for %d responses, %v", len(files), len(responses), err)
	}
}

var testTime = time.Date(2026, time.March, 4, 9, 30, 0, 0, time.UTC)

func testID(n byte) domain.CampaignID {
	return domain.CampaignID{0x01, 0x99, 0, 0, 0, 0, 0x70, 0, 0x80, 14: 0, 15: n}
}

// snapshots builds one campaign for each shape of the response.
func snapshots(t *testing.T) map[string]campaign.Snapshot {
	t.Helper()
	generationID := domain.GenerationID(testID(9))
	example := composer.Examples[0]
	rule := domain.Rule{All: example.Answer.Rule.All}
	counts := domain.RecipientCounts{Unique: 4500, Channels: map[domain.Channel]domain.ChannelCount{
		domain.SMS:   {Recipients: 3000, Blocked: []domain.BlockedCount{{Reason: "landline", Count: 7}}},
		domain.Email: {Recipients: 3500, Blocked: []domain.BlockedCount{}},
	}}
	base := domain.CampaignState{
		ID: testID(1), Prompt: example.Prompt, Status: domain.CampaignReady, Version: 3, Unsupported: []string{},
		Rule: &rule, Brief: &example.Answer.Brief, Counts: &counts, Channels: domain.Channels[:], CreatedAt: testTime,
	}
	build := func(g domain.GenerationState, change func(*domain.CampaignState)) campaign.Snapshot {
		state := base
		change(&state)
		c, err := domain.RestoreCampaign(state)
		if err != nil {
			t.Fatal(err)
		}
		g.ID, g.CampaignID = generationID, state.ID
		generation, err := domain.RestoreGeneration(g)
		if err != nil {
			t.Fatal(err)
		}
		return campaign.Snapshot{Campaign: c, Generation: &generation, ReadAt: testTime}
	}
	reason, stage, code := "Bu bir kampanya isteği değil.", domain.RuleStage, "invalid_output"
	noRule := func(s *domain.CampaignState) { s.Rule, s.Brief, s.Counts, s.Channels = nil, nil, nil, nil }
	launched := func(status domain.CampaignStatus) campaign.Snapshot {
		return build(domain.GenerationState{Kind: domain.ContentGeneration, Status: domain.GenerationSucceeded, Runs: 1},
			func(s *domain.CampaignState) {
				s.SMS, s.Email = &domain.SMSContent{Text: example.SMS}, &example.Email
				s.Status, s.LaunchedAt, s.ExpandedAt, s.UniqueRecipients = status, &testTime, &testTime, &counts.Unique
			})
	}
	channel := func(state domain.CampaignChannelState, counts ...domain.StatusCount) campaign.ChannelProgress {
		c, err := domain.RestoreCampaignChannel(state)
		if err != nil {
			t.Fatal(err)
		}
		return campaign.ChannelProgress{Channel: c, Counts: counts}
	}
	refused := domain.CancelledContent
	sending, completed := launched(domain.CampaignSending), launched(domain.CampaignCompleted)
	sending.Channels = []campaign.ChannelProgress{
		channel(domain.CampaignChannelState{Channel: domain.SMS, Status: domain.ChannelSending, Target: 3000},
			domain.StatusCount{Status: domain.Delivered, Count: 612}, domain.StatusCount{Status: domain.Failed, Reason: "landline", Count: 14},
			domain.StatusCount{Status: domain.Pending, Count: 2063}, domain.StatusCount{Status: domain.Pending, Reason: "retry", Count: 9},
			domain.StatusCount{Status: domain.ProviderSent, Count: 200}, domain.StatusCount{Status: domain.Sending, Count: 100},
			domain.StatusCount{Status: domain.Unknown, Count: 2}),
		channel(domain.CampaignChannelState{
			Channel: domain.Email, Status: domain.ChannelCancelling, Target: 3500, CancelReason: &refused,
		}, domain.StatusCount{Status: domain.Failed, Reason: "content_rejected", Count: 100},
			domain.StatusCount{Status: domain.Pending, Count: 3400}),
	}
	sending.Channels[0].Pause = &domain.Pause{Reason: domain.PausedRateLimited, Until: testTime.Add(time.Minute)}
	nextRetry := testTime.Add(5 * time.Minute)
	sending.Channels[0].NextRetry = &nextRetry
	completed.Channels = []campaign.ChannelProgress{
		channel(domain.CampaignChannelState{Channel: domain.SMS, Status: domain.ChannelCompleted, FinishedAt: &testTime}),
		channel(domain.CampaignChannelState{Channel: domain.Email, Status: domain.ChannelCompleted, Target: 3500, FinishedAt: &testTime},
			domain.StatusCount{Status: domain.Delivered, Count: 3400}, domain.StatusCount{Status: domain.ProviderSent, Count: 60},
			domain.StatusCount{Status: domain.Skipped, Reason: "consent_revoked", Count: 30},
			domain.StatusCount{Status: domain.Unconfirmed, Reason: "no_result", Count: 10}),
	}
	return map[string]campaign.Snapshot{
		"sending": sending, "completed": completed,
		"generating": build(domain.GenerationState{Kind: domain.RuleGeneration, Status: domain.GenerationQueued},
			func(s *domain.CampaignState) {
				noRule(s)
				s.Status, s.GenerationID = domain.CampaignGenerating, &generationID
			}),
		"rejected": build(domain.GenerationState{Kind: domain.RuleGeneration, Status: domain.GenerationSucceeded, Runs: 1},
			func(s *domain.CampaignState) {
				noRule(s)
				s.Status, s.RejectionReason = domain.CampaignRejected, &reason
			}),
		"failed": build(domain.GenerationState{
			Kind: domain.RuleGeneration, Status: domain.GenerationFailed, Runs: 1, Failure: domain.AIInvalidOutput,
		}, func(s *domain.CampaignState) {
			noRule(s)
			s.Status, s.FailureStage, s.FailureCode = domain.CampaignFailed, &stage, &code
		}),
		"writing": build(domain.GenerationState{Kind: domain.ContentGeneration, Status: domain.GenerationRunning, Runs: 2},
			func(s *domain.CampaignState) { s.GenerationID = &generationID }),
		"unsupported": build(domain.GenerationState{Kind: domain.RuleGeneration, Status: domain.GenerationSucceeded, Runs: 1},
			func(s *domain.CampaignState) { s.Unsupported = []string{"hava durumu"} }),
		"ready": build(domain.GenerationState{Kind: domain.ContentGeneration, Status: domain.GenerationSucceeded, Runs: 1},
			func(s *domain.CampaignState) {
				sms := domain.SMSContent{Text: strings.Repeat("Uzun metin ", 20) + "%40 indirim"}
				s.SMS, s.Email = &sms, &example.Email
			}),
	}
}
