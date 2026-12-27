package composer

import (
	"encoding/json/v2"
	"slices"
	"strings"
	"testing"

	"smart-campaign-composer/internal/domain"
)

func TestTextReader_FindsTheTextsInAnyPieces(t *testing.T) {
	sms := "Merhaba \"Ayşe\"\n%15 \\ 🎉 indirim"
	raw, err := json.Marshal(map[string]any{
		"sms_text": sms, "other": "ignored",
		"email": map[string]any{"subject": "Konu", "paragraphs": []string{"Bir", "İki"}, "button_text": "Git"},
	}, json.Deterministic(true))
	if err != nil {
		t.Fatal(err)
	}
	// An AI may also escape characters it does not have to.
	escaped := strings.ReplaceAll(strings.ReplaceAll(string(raw), "🎉", `\ud83c\udf89`), "ş", `\u015f`)
	want := map[string]string{
		"sms.text": sms, "email.subject": "Konu", "email.paragraphs.0": "Bir", "email.paragraphs.1": "İki",
		"email.button_text": "Git",
	}
	for size := 1; size <= len(escaped); size += 7 {
		var reader textReader
		got := map[string]string{}
		for piece := range slices.Chunk([]rune(escaped), size) {
			for _, part := range reader.read(string(piece)) {
				got[part.Field] += part.Delta
			}
		}
		for field, text := range want {
			if got[field] != text {
				t.Errorf("pieces of %d: %s = %q, want %q", size, field, got[field], text)
			}
		}
		if len(got) != len(want) {
			t.Errorf("pieces of %d: %v", size, got)
		}
	}
}

func TestReadRule(t *testing.T) {
	answer := func(change func(*RuleAnswer)) string {
		var a RuleAnswer
		raw, _ := json.Marshal(Examples[0].Answer)
		if err := json.Unmarshal(raw, &a); err != nil {
			t.Fatal(err)
		}
		change(&a)
		raw, _ = json.Marshal(a)
		return string(raw)
	}
	unknownCity := []domain.Group{{Any: []domain.Condition{{
		Kind: domain.KindProfile, Field: "city", Op: domain.OpEq, Value: domain.Text("Atlantis"),
	}}}}

	got, err := readRule(answer(func(a *RuleAnswer) { a.Channels = nil }))
	if err != nil || !slices.Equal(got.channels, domain.Channels[:]) {
		t.Errorf("no channel named: %v, %v; want both", got.channels, err)
	}
	got, err = readRule(answer(func(a *RuleAnswer) { a.Rule.All = append(a.Rule.All, unknownCity...) }))
	if err != nil || len(got.audience.Unsupported) != 1 {
		t.Errorf("unknown city: %+v, %v; want a warning", got.audience.Unsupported, err)
	}
	got, err = readRule(answer(func(a *RuleAnswer) { a.Rule.All = unknownCity }))
	if err != nil || got.rejection == "" {
		t.Errorf("nothing left of the rule: %+v, %v; want a rejection, never everybody", got, err)
	}
	for name, raw := range map[string]string{
		"not json":            "Tabii, işte kural:",
		"unknown field":       `{"sql": "DROP TABLE customers"}`,
		"unknown channel":     answer(func(a *RuleAnswer) { a.Channels = []domain.Channel{"push"} }),
		"no offer":            answer(func(a *RuleAnswer) { a.Brief.Offer = "" }),
		"rejected, no reason": answer(func(a *RuleAnswer) { a.IsCampaign, a.RejectionReason = false, "" }),
		"empty rule":          answer(func(a *RuleAnswer) { a.Rule.All = nil }),
	} {
		if _, err := readRule(raw); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestReadTexts_NeedsEveryAskedChannel(t *testing.T) {
	if _, err := readTexts(`{"sms_text":"Merhaba"}`, []domain.Channel{domain.SMS}); err != nil {
		t.Error(err)
	}
	for name, raw := range map[string]string{
		"missing email": `{"sms_text":"Merhaba"}`,
		"endless text":  `{"sms_text":"` + strings.Repeat("x", maxFieldLength+1) + `","email":{"subject":"a","heading":"b","paragraphs":["c"],"button_text":"d"}}`,
	} {
		if _, err := readTexts(raw, domain.Channels[:]); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}
