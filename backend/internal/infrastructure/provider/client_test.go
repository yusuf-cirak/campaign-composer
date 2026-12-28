package provider

import (
	"encoding/json/jsontext"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"smart-campaign-composer/internal/application/delivery"
	"smart-campaign-composer/internal/domain"
)

func example(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "contract", "testdata", "provider", name))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func person(t *testing.T, id, address, name string) delivery.Person {
	t.Helper()
	p := delivery.Person{Address: address, Variables: map[string]string{"first_name": name}}
	if err := p.Delivery.UnmarshalText([]byte(id)); err != nil {
		t.Fatal(err)
	}
	return p
}

func messages(t *testing.T) (sms, email delivery.Message) {
	t.Helper()
	const first, second = "0197a3c0-1c00-7000-8000-000000000011", "0197a3c0-1c00-7000-8000-000000000012"
	var batch domain.BatchID
	if err := batch.UnmarshalText([]byte("0197a3c0-1c00-7000-8000-000000000001")); err != nil {
		t.Fatal(err)
	}
	var campaign domain.CampaignID
	if err := campaign.UnmarshalText([]byte("0197a3c0-1c00-7000-8000-000000000021")); err != nil {
		t.Fatal(err)
	}
	sms = delivery.Message{
		Channel: domain.SMS, Campaign: campaign, Batch: batch, Text: "Merhaba {{first_name}}, %15 indirim seni bekliyor. RET yaz 1234",
		To: []delivery.Person{person(t, first, "+905550000001", "Ayşe"), person(t, second, "+905550000002", "Değerli müşterimiz")},
	}
	email = delivery.Message{
		Channel: domain.Email, Campaign: campaign, Batch: batch, Subject: "Sepetin seni bekliyor", HTML: "<p>Merhaba {{first_name}}</p>",
		To: []delivery.Person{person(t, first, "musteri1@example.com", "&lt;b&gt;Ayşe&lt;/b&gt;")},
	}
	return sms, email
}

func canonical(t *testing.T, raw []byte) string {
	t.Helper()
	value := jsontext.Value(raw)
	if err := value.Canonicalize(); err != nil {
		t.Fatal(err)
	}
	return string(value)
}

func TestSend_RequestMatchesTheSharedExamples(t *testing.T) {
	t.Parallel()
	sms, email := messages(t)
	for file, m := range map[string]delivery.Message{"send-sms.json": sms, "send-email.json": email} {
		got, err := encode(m)
		if err != nil {
			t.Fatal(err)
		}
		if diff := cmp.Diff(canonical(t, example(t, file)), canonical(t, got)); diff != "" {
			t.Errorf("%s: %s", file, diff)
		}
	}
}

func TestSend_ClientNeverRepeatsARequest(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		answer http.HandlerFunc
		want   domain.OutcomeKind
	}{
		"cut connection": {func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }, domain.Unanswered},
		"reset connection": {func(w http.ResponseWriter, _ *http.Request) {
			conn, _, err := http.NewResponseController(w).Hijack()
			if err == nil {
				if tcp, ok := conn.(*net.TCPConn); ok {
					_ = tcp.SetLinger(0)
				}
				_ = conn.Close()
			}
		}, domain.Unanswered},
		"redirect": {func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Location", "/v1/sms/messages")
			w.WriteHeader(http.StatusTemporaryRedirect)
		}, domain.Misconfigured},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var requests atomic.Int32
			isGood := atomic.Bool{}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if isGood.Load() {
					w.WriteHeader(http.StatusAccepted)
					return
				}
				requests.Add(1)
				if r.Header.Get("Idempotency-Key") != "" || r.Header.Get("Authorization") != "Bearer key" {
					t.Errorf("headers: %v", r.Header)
				}
				tt.answer(w, r)
			}))
			t.Cleanup(server.Close)
			client := NewClient(server.URL, "key")
			sms, _ := messages(t)
			isGood.Store(true) // a used connection is what net/http would repeat a request on
			if got := client.Send(t.Context(), sms); got.Kind != domain.Accepted {
				t.Fatalf("%+v", got)
			}
			isGood.Store(false)
			if got := client.Send(t.Context(), sms); got.Kind != tt.want || requests.Load() != 1 {
				t.Errorf("%+v after %d requests", got, requests.Load())
			}
		})
	}
}

func TestSend_AnswersBecomeOutcomes(t *testing.T) {
	t.Parallel()
	sms, _ := messages(t)
	for name, tt := range map[string]struct {
		status           int
		body, retryAfter string
		want             domain.Outcome
	}{
		"accepted":              {202, string(example(t, "accepted.json")), "", domain.Outcome{Kind: domain.Accepted, OperationID: "op-1"}},
		"accepted, broken body": {202, "{", "", domain.Outcome{Kind: domain.Accepted}},
		"limit in seconds":      {429, "", "7", domain.Outcome{Kind: domain.RateLimited, RetryAfter: 7 * time.Second}},
		"limit without a time":  {429, "", "soon", domain.Outcome{Kind: domain.RateLimited}},
		"limit in the past":     {429, "", "Mon, 02 Jan 2006 15:04:05 GMT", domain.Outcome{Kind: domain.RateLimited}},
		"limit negative":        {429, "", "-5", domain.Outcome{Kind: domain.RateLimited}},
		"limit senseless":       {429, "", "999999999", domain.Outcome{Kind: domain.RateLimited, RetryAfter: longestRetryAfter}},
		"unavailable":           {503, "", "", domain.Outcome{Kind: domain.Unavailable}},
		"wrong key":             {401, "", "", domain.Outcome{Kind: domain.AuthFailed}},
		"one person":            {400, string(example(t, "error-person.json")), "", domain.Outcome{Kind: domain.RecipientInvalid, Refused: []domain.DeliveryID{sms.To[1].Delivery}}},
		"whole request":         {400, string(example(t, "error-request.json")), "", domain.Outcome{Kind: domain.RequestRejected}},
		"400 of a proxy":        {400, "<html>", "", domain.Outcome{Kind: domain.Misconfigured}},
		"400 without a code":    {400, `{"errors":[{"message":"no"}]}`, "", domain.Outcome{Kind: domain.Misconfigured}},
		"400 beyond the list":   {400, `{"errors":[{"code":1,"context":"$.to[2].address"}]}`, "", domain.Outcome{Kind: domain.Misconfigured}},
		"request timeout":       {408, "", "", domain.Outcome{Kind: domain.Unanswered}},
		"redirect":              {302, "", "", domain.Outcome{Kind: domain.Misconfigured}},
		"unavailable for long":  {503, "", "90", domain.Outcome{Kind: domain.Unavailable, RetryAfter: 90 * time.Second}},
		"unlisted 4xx":          {404, "", "", domain.Outcome{Kind: domain.Misconfigured}},
		"broken server":         {500, "", "", domain.Outcome{Kind: domain.Unanswered}},
		"broken gateway":        {502, "", "", domain.Outcome{Kind: domain.Unanswered}},
		"another success":       {200, "", "", domain.Outcome{Kind: domain.Unanswered}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if tt.retryAfter != "" {
					w.Header().Set("Retry-After", tt.retryAfter)
				}
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			}))
			t.Cleanup(server.Close)
			got := NewClient(server.URL, "key").Send(t.Context(), sms)
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Error(diff)
			}
		})
	}
	if got := NewClient("http://127.0.0.1:1", "key").Send(t.Context(), sms); got.Kind != domain.Unavailable {
		t.Errorf("nobody listens: %+v", got)
	}
}
