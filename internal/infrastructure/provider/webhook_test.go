package provider

import (
	"encoding/json/v2"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"smart-campaign-composer/internal/domain"
)

func TestWebhook_SharedExamples(t *testing.T) {
	t.Parallel()
	var signed struct {
		Secret    string `json:"secret"`
		Timestamp string `json:"timestamp"`
		BodyFile  string `json:"body_file"`
		Signature string `json:"signature"`
	}
	if err := json.Unmarshal(example(t, "signature.json"), &signed); err != nil {
		t.Fatal(err)
	}
	body := example(t, signed.BodyFile)
	seconds, err := strconv.ParseInt(signed.Timestamp, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Unix(seconds, 0)
	check := func(secret, timestamp, signature string, body []byte, now time.Time) bool {
		return CheckSignature(secret, timestamp, signature, body, now) == nil
	}
	if !check(signed.Secret, signed.Timestamp, signed.Signature, body, at.Add(4*time.Minute)) {
		t.Error("the example is refused")
	}
	for name, isAccepted := range map[string]bool{
		"other secret":    check("other", signed.Timestamp, signed.Signature, body, at),
		"other time":      check(signed.Secret, strconv.FormatInt(seconds+1, 10), signed.Signature, body, at),
		"other body":      check(signed.Secret, signed.Timestamp, signed.Signature, append(body, ' '), at),
		"no signature":    check(signed.Secret, signed.Timestamp, "", body, at),
		"six minutes old": check(signed.Secret, signed.Timestamp, signed.Signature, body, at.Add(6*time.Minute)),
		"from the future": check(signed.Secret, signed.Timestamp, signed.Signature, body, at.Add(-6*time.Minute)),
	} {
		if isAccepted {
			t.Errorf("%s: accepted", name)
		}
	}
	events, broken, err := ParseWebhook(body)
	if err != nil || broken != 0 || len(events) != 2 {
		t.Fatalf("%d events, %d broken, %v", len(events), broken, err)
	}
	if e := events[0]; e.ID != "evt-1" || e.Result.Status != domain.ResultUndelivered || e.Result.Code != "30003" ||
		e.Result.Delivery.String() != "0197a3c0-1c00-7000-8000-000000000011" || e.OccurredAt.IsZero() {
		t.Errorf("%+v", e)
	}
}

func TestWebhook_BrokenEventsAreLeftOut(t *testing.T) {
	t.Parallel()
	const good = `{"event_id":"a","occurred_at":"2026-12-27T10:00:00Z","status":"delivered","error_code":null,"to":"+905550000001",
		"tags":{"delivery_id":"0197a3c0-1c00-7000-8000-000000000011","batch_id":"0197a3c0-1c00-7000-8000-000000000001"}}`
	change := func(old, now string) string { return strings.Replace(good, old, now, 1) }
	for name, tt := range map[string]struct {
		body           string
		events, broken int
		isRefused      bool
	}{
		"unknown field":    {"[" + change(`"to"`, `"new":{"x":1},"to"`) + "]", 1, 0, false},
		"unknown status":   {"[" + good + "," + change("delivered", "opened") + "]", 1, 1, false},
		"no result yet":    {"[" + good + "," + change("delivered", "sent") + "]", 1, 1, false},
		"no id":            {"[" + change(`"a"`, `""`) + "," + good + "]", 1, 1, false},
		"address as id":    {"[" + change(`"a"`, `"biri@example.com"`) + "," + good + "]", 1, 1, false},
		"bad delivery id":  {"[" + good + "," + change("0197a3c0-1c00-7000-8000-000000000011", "x") + "]", 1, 1, false},
		"wrong type":       {"[" + good + `,7,{"status":{}}]`, 1, 2, false},
		"duplicate field":  {"[" + change(`"to"`, `"status":"failed","to"`) + "]", 0, 0, true},
		"cut off":          {"[" + good, 0, 0, true},
		"not a list":       {good, 0, 0, true},
		"null":             {"null", 0, 0, true},
		"nothing happened": {"[]", 0, 0, false},
	} {
		events, broken, err := ParseWebhook([]byte(tt.body))
		if len(events) != tt.events || broken != tt.broken || (err != nil) != tt.isRefused {
			t.Errorf("%s: %d events, %d broken, %v", name, len(events), broken, err)
		}
		if err != nil && !errors.Is(err, ErrBadWebhook) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestLookup_ReadsAllPagesOrNothing(t *testing.T) {
	t.Parallel()
	pages := map[string]string{"": string(example(t, "query-page-1.json")), "1": string(example(t, "query-page-2.json"))}
	for name, tt := range map[string]struct {
		second string // instead of the example
		status int
		want   int
	}{
		"both pages":     {pages["1"], 200, 2},
		"second fails":   {"", 503, 0},
		"second unknown": {"", 404, 0},
		"second broken":  {`{"messages": [`, 200, 0},
		"second changed": {`{"items": []}`, 200, 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.FormValue("page_size") != "1000" || r.Header.Get("Authorization") != "Bearer key" {
					t.Errorf("asked for %s", r.URL.RawQuery)
				}
				if token := r.FormValue("page_token"); token == "" {
					_, _ = w.Write([]byte(pages[""]))
					return
				}
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.second))
			}))
			t.Cleanup(server.Close)
			sms, _ := messages(t)
			results, err := NewClient(server.URL, "key").Lookup(t.Context(), domain.SMS, sms.Batch)
			if len(results) != tt.want || (err != nil) != (tt.want == 0) {
				t.Fatalf("%d results, %v", len(results), err)
			}
			if tt.want == 2 && (results[0].Status != domain.ResultUndelivered || results[1].Status != domain.ResultSent) {
				t.Errorf("%+v", results)
			}
		})
	}
}
