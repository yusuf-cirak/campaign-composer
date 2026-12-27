package postgres

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"testing"

	"smart-campaign-composer/internal/domain"
)

// Rows with these shapes exist. A changed name would not fail: old rows would read as empty fields.
func TestStoredJSON_KeepsItsShape(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		into   any
		stored string
	}{
		"brief":            {new(domain.Brief), `{"offer":"a","discount_percent":15,"tone":"b","goal":"c"}`},
		"email_content":    {new(domain.EmailContent), `{"subject":"a","heading":"b","paragraphs":["c"],"button_text":"d"}`},
		"recipient_counts": {new(domain.RecipientCounts), `{"channels":{"sms":{"recipients":2,"blocked":[{"reason":"hard_bounce","count":1}]}},"unique":2}`},
		"rule": {new(domain.Rule), `{"all":[{"any":[{"kind":"behavior","type":"cart_add","within_days":30,` +
			`"where":[{"property":"category","op":"in","value":["a"]}],"metric":"count","op":"gte","value":1,"negate":false}]}]}`},
	} {
		if err := json.Unmarshal([]byte(tt.stored), tt.into, json.RejectUnknownMembers(true)); err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		raw, err := json.Marshal(tt.into)
		got, want := jsontext.Value(raw), jsontext.Value(tt.stored)
		if err != nil || got.Canonicalize() != nil || want.Canonicalize() != nil || string(got) != string(want) {
			t.Errorf("%s is written as %s, stored rows have %s", name, got, want)
		}
	}
}
