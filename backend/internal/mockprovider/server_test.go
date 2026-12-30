package mockprovider

import (
	"bytes"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/google/go-cmp/cmp"
	"go.uber.org/zap"

	"smart-campaign-composer/internal/infrastructure/config"
)

func example(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "contract", "testdata", "provider", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

type hook struct {
	at        time.Time
	channel   string
	timestamp string
	signature string
	body      []byte
	events    []event
}

type fixture struct {
	client *http.Client
	t      *testing.T
	server *Server
	url    string

	mu     sync.Mutex
	hooks  []hook
	status int
}

// start runs a provider with a receiver for its webhooks. All random faults are off unless changed.
func start(t *testing.T, change func(*config.MockProvider)) *fixture {
	t.Helper()
	f := &fixture{t: t, status: http.StatusOK}
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			return // the test ended and closed the provider while it was sending
		}
		h := hook{at: time.Now(), channel: strings.TrimPrefix(r.URL.Path, "/webhooks/"), body: body,
			timestamp: r.Header.Get(timestampHeader), signature: r.Header.Get(signatureHeader)}
		if err := json.Unmarshal(body, &h.events); err != nil {
			t.Error(err)
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		f.hooks = append(f.hooks, h)
		w.WriteHeader(f.status)
	}))
	cfg := config.MockProvider{
		WebhookURL: receiver.URL + "/webhooks", WebhookSecret: config.NewSecret("hook-secret"),
		ProviderKey: config.NewSecret("key"), RandomSeed: 7,
	}
	if change != nil {
		change(&cfg)
	}
	f.server = New(cfg, zap.NewNop())
	server := httptest.NewServer(f.server)
	f.url = server.URL
	// A closing test server cuts the idle connections of the default client, also those of other tests.
	f.client = &http.Client{Transport: &http.Transport{}}
	t.Cleanup(func() { f.client.CloseIdleConnections(); f.server.Close(); server.Close(); receiver.Close() })
	return f
}

func (f *fixture) call(method, path string, body any) (*http.Response, string) {
	f.t.Helper()
	raw, isRaw := body.([]byte)
	if !isRaw {
		raw, _ = json.Marshal(body)
	}
	request, err := http.NewRequestWithContext(f.t.Context(), method, f.url+path, bytes.NewReader(raw))
	if err != nil {
		f.t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer key")
	response, err := f.client.Do(request)
	if err != nil {
		f.t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	text, _ := io.ReadAll(response.Body)
	return response, string(text)
}

func (f *fixture) script(s string) {
	f.t.Helper()
	if response, body := f.call("POST", "/admin/scenario", []byte(s)); response.StatusCode != http.StatusNoContent {
		f.t.Fatalf("scenario: %d %s", response.StatusCode, body)
	}
}

func (f *fixture) seen() []hook {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.hooks)
}

func (f *fixture) waitHooks(n int) []hook {
	f.t.Helper()
	for deadline := time.Now().Add(10 * time.Second); len(f.seen()) < n; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			f.t.Fatalf("%d webhooks, want %d", len(f.seen()), n)
		}
	}
	return f.seen()
}

func batchOf(n int, batch string) sendRequest {
	r := sendRequest{Content: content{Text: "Merhaba {{first_name}}"}}
	for i := range n {
		r.To = append(r.To, recipient{
			Address: fmt.Sprintf("+9055500%05d", i), Variables: map[string]string{"first_name": fmt.Sprint("Kişi", i)},
			Tags: map[string]string{"delivery_id": uuid.NewV7().String(), "batch_id": batch},
		})
	}
	return r
}

func newBatch() string { return uuid.NewV7().String() }

func TestContract_ExamplesFit(t *testing.T) {
	t.Parallel()
	roundTrip := func(name string, into any) {
		t.Helper()
		raw := example(t, name)
		if err := json.Unmarshal(raw, into, json.RejectUnknownMembers(true)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		again, err := json.Marshal(into)
		if err != nil {
			t.Fatal(err)
		}
		var want, got any
		_, _ = json.Unmarshal(raw, &want), json.Unmarshal(again, &got)
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("%s changed on the way (-file +ours):\n%s", name, diff)
		}
	}
	roundTrip("send-sms.json", &sendRequest{})
	roundTrip("send-email.json", &sendRequest{})
	roundTrip("accepted.json", &accepted{})
	roundTrip("error-person.json", &errorBody{})
	roundTrip("error-request.json", &errorBody{})
	roundTrip("query-page-1.json", &queryResponse{})
	roundTrip("query-page-2.json", &queryResponse{})
	roundTrip("webhook.json", &[]event{})

	var fixed struct {
		Secret, Timestamp, Signature string
		BodyFile                     string `json:"body_file"`
	}
	if err := json.Unmarshal(example(t, "signature.json"), &fixed, json.MatchCaseInsensitiveNames(true)); err != nil {
		t.Fatal(err)
	}
	if got := sign(fixed.Secret, fixed.Timestamp, example(t, fixed.BodyFile)); got != fixed.Signature {
		t.Errorf("signature %s, want %s", got, fixed.Signature)
	}
}

func TestSend_AcceptsAndReportsLater(t *testing.T) {
	t.Parallel()
	f := start(t, nil)
	f.script(`{"channel":"sms","outcomes":[{"address":"+905550000001","error_code":"30003"}]}`)
	response, body := f.call("POST", "/v1/sms/messages", example(t, "send-sms.json"))
	var answer map[string]any
	if err := json.Unmarshal([]byte(body), &answer); err != nil || response.StatusCode != http.StatusAccepted {
		t.Fatalf("%d %s", response.StatusCode, body)
	}
	if len(answer) != 1 || answer["operationId"] == "" {
		t.Errorf("the answer must hold only the operation: %s", body)
	}
	h := f.waitHooks(1)[0]
	if h.channel != "sms" || h.signature != sign("hook-secret", h.timestamp, h.body) {
		t.Errorf("webhook to %s is not signed correctly", h.channel)
	}
	if h.events[0].Status != undelivered || *h.events[0].ErrorCode != "30003" || h.events[1].Status != delivered {
		t.Errorf("events: %s", h.body)
	}
	var sentRequest sendRequest
	_ = json.Unmarshal(example(t, "send-sms.json"), &sentRequest)
	if diff := cmp.Diff(sentRequest.To[1].Tags, h.events[1].Tags); diff != "" {
		t.Errorf("tags did not come back: %s", diff)
	}
	if _, list := f.call("GET", "/admin/received", nil); !strings.Contains(list, "Merhaba Ayşe,") {
		t.Errorf("variables were not filled: %s", list)
	}
	unauthorized, _ := http.Post(f.url+"/v1/sms/messages", "application/json", strings.NewReader("{}"))
	if unauthorized.StatusCode != http.StatusUnauthorized {
		t.Errorf("without a key: %d", unauthorized.StatusCode)
	}
}

func TestSend_LimitsEachChannelPerSecond(t *testing.T) {
	t.Parallel()
	f := start(t, nil)
	post := func(channel string, n int) *http.Response {
		r, _ := f.call("POST", "/v1/"+channel+"/messages", batchOf(n, newBatch()))
		return r
	}
	if got := post("sms", 100).StatusCode; got != http.StatusAccepted {
		t.Fatalf("first 100: %d", got)
	}
	begin := time.Now() // the window is open by now, however long the request took
	first, second := post("sms", 1), post("sms", 1)
	if first.StatusCode != http.StatusTooManyRequests || second.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("over the limit: %d, %d", first.StatusCode, second.StatusCode)
	}
	if _, err := strconv.Atoi(first.Header.Get("Retry-After")); err != nil {
		t.Errorf("first Retry-After is not in seconds: %q", first.Header.Get("Retry-After"))
	}
	if _, err := http.ParseTime(second.Header.Get("Retry-After")); err != nil {
		t.Errorf("second Retry-After is not a date: %q", second.Header.Get("Retry-After"))
	}
	if got := post("email", 100).StatusCode; got != http.StatusAccepted {
		t.Errorf("email while sms is full: %d", got)
	}
	time.Sleep(time.Until(begin.Add(1100 * time.Millisecond))) // the window itself is under test
	if got := post("sms", 100).StatusCode; got != http.StatusAccepted {
		t.Errorf("after the window: %d", got)
	}
}

func TestLimit_WindowSlides(t *testing.T) {
	t.Parallel()
	c, now := newChannel("sms", 1), time.Now()
	for _, tt := range []struct {
		after time.Duration
		count int
		want  bool
	}{{0, 60, true}, {900, 40, true}, {950, 1, false}, {1000, 60, true}, {1100, 1, false}, {1900, 40, true}} {
		if got := c.allow(tt.count, now.Add(tt.after*time.Millisecond)); got != tt.want {
			t.Errorf("%d people at %d ms: %v", tt.count, tt.after, got)
		}
	}
}

func TestQuery_Pages(t *testing.T) {
	t.Parallel()
	f := start(t, nil)
	batch := newBatch()
	f.call("POST", "/v1/sms/messages", batchOf(60, batch))
	read := func(params string) (int, queryResponse) {
		r, body := f.call("GET", "/v1/sms/messages?batch_id="+batch+params, nil)
		var page queryResponse
		if err := json.Unmarshal([]byte(body), &page); r.StatusCode == http.StatusOK && err != nil {
			t.Fatal(err)
		}
		return r.StatusCode, page
	}
	_, first := read("")
	if len(first.Messages) != 50 || first.Pagination.Next == nil {
		t.Fatalf("default page: %d people, next %v", len(first.Messages), first.Pagination.Next)
	}
	if _, second := read("&page_token=" + *first.Pagination.Next); len(second.Messages) != 10 || second.Pagination.Next != nil {
		t.Errorf("second page: %d people", len(second.Messages))
	}
	if _, all := read("&page_size=1000"); len(all.Messages) != 60 {
		t.Errorf("large page: %d people", len(all.Messages))
	}
	f.script(`{"channel":"sms","queries":{"max_page_size":25,"responses":[{"status":200},{"status":503}]}}`)
	if status, page := read("&page_size=1000"); status != 200 || len(page.Messages) != 25 {
		t.Errorf("shrunk page: %d with %d people", status, len(page.Messages))
	}
	if status, _ := read("&page_size=1000&page_token=25"); status != 503 {
		t.Errorf("scripted second page: %d, want 503", status)
	}
}

func TestQuery_UnknownBatches(t *testing.T) {
	t.Parallel()
	old := newBatch()
	time.Sleep(2 * time.Millisecond) // the id holds milliseconds
	f := start(t, nil)
	if r, body := f.call("GET", "/v1/sms/messages?batch_id="+old, nil); r.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("a batch from before the restart: %d %s, want 503", r.StatusCode, body)
	}
	time.Sleep(2 * time.Millisecond)
	if r, body := f.call("GET", "/v1/sms/messages?batch_id="+newBatch(), nil); r.StatusCode != http.StatusOK || !strings.Contains(body, `"messages":[]`) {
		t.Errorf("a new batch nobody sent: %d %s", r.StatusCode, body)
	}
}

func TestScenario_Responses(t *testing.T) {
	t.Parallel()
	f := start(t, func(c *config.MockProvider) { c.RequestErrors, c.RateLimited, c.PersonErrors = 1, 1, 1 })
	f.script(`{"channel":"sms","responses":[
		{"status":429,"retry_after":"30"}, {"status":202,"no_reply":true},
		{"status":400,"body":"{\"errors\":[{\"code\":21614,\"message\":\"x\",\"context\":\"$.to[0].address\"}]}"},
		{"status":400,"body":"<html>bad"}, {"status":401}]}`)
	send := func(batch string) (int, string, http.Header) {
		r, body := f.call("POST", "/v1/sms/messages", batchOf(1, batch))
		return r.StatusCode, body, r.Header
	}
	if status, _, header := send(newBatch()); status != 429 || header.Get("Retry-After") != "30" {
		t.Errorf("first answer: %d %v", status, header)
	}

	silent := newBatch()
	body, _ := json.Marshal(batchOf(1, silent))
	request, _ := http.NewRequest(http.MethodPost, f.url+"/v1/sms/messages", bytes.NewReader(body))
	request.Header.Set("Authorization", "Bearer key")
	if response, err := (&http.Client{Timeout: 200 * time.Millisecond}).Do(request); err == nil {
		t.Errorf("a silent acceptance answered %d", response.StatusCode)
	}
	if _, page := f.call("GET", "/v1/sms/messages?batch_id="+silent, nil); !strings.Contains(page, silent) {
		t.Errorf("the silent request was not accepted: %s", page)
	}

	if status, body, _ := send(newBatch()); status != 400 || !strings.Contains(body, "$.to[0].address") {
		t.Errorf("400 naming a person: %d %s", status, body)
	}
	if status, body, _ := send(newBatch()); status != 400 || body != "<html>bad" {
		t.Errorf("400 without a person: %d %s", status, body)
	}
	if status, _, _ := send(newBatch()); status != 401 {
		t.Errorf("401: %d", status)
	}
	for range 5 { // every random rate is 1, yet the scenario switches them off
		if status, body, _ := send(newBatch()); status != http.StatusAccepted {
			t.Errorf("after the script: %d %s", status, body)
		}
	}
	f.call("DELETE", "/admin/scenario", nil)
	if status, _, _ := send(newBatch()); status != 429 {
		t.Errorf("after the reset: %d, want the random 429", status)
	}
}

func TestWebhook_Delivery(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		channel, webhooks string
		status            int
		check             func(*testing.T, *fixture, time.Time)
	}{
		"late": {"sms", `{"delay_ms":300}`, 200, func(t *testing.T, f *fixture, begin time.Time) {
			if h := f.waitHooks(1)[0]; h.at.Sub(begin) < 300*time.Millisecond {
				t.Errorf("came after %v", h.at.Sub(begin))
			}
		}},
		"twice": {"sms", `{"duplicate":true}`, 200, func(t *testing.T, f *fixture, _ time.Time) {
			if h := f.waitHooks(2); h[0].events[0].EventID != h[1].events[0].EventID {
				t.Error("the copy has another event id")
			}
		}},
		"out of order": {"email", `{"shuffle":true}`, 200, func(t *testing.T, f *fixture, _ time.Time) {
			if h := f.waitHooks(2); h[0].events[0].Status != delivered || h[1].events[0].Status != deferred {
				t.Errorf("%s then %s", h[0].events[0].Status, h[1].events[0].Status)
			}
		}},
		"never": {"sms", `{"drop":true}`, 200, func(t *testing.T, f *fixture, _ time.Time) {
			f.server.reports.Wait()
			if n := len(f.seen()); n != 0 {
				t.Errorf("%d webhooks came", n)
			}
		}},
		"sms is not repeated": {"sms", `{}`, 500, func(t *testing.T, f *fixture, _ time.Time) {
			f.server.reports.Wait()
			if n := len(f.seen()); n != 1 {
				t.Errorf("%d attempts, want 1", n)
			}
		}},
		"email is repeated with a new signature": {"email", `{}`, 500, func(t *testing.T, f *fixture, _ time.Time) {
			h := f.waitHooks(3)
			if h[0].timestamp == h[2].timestamp || h[2].signature != sign("hook-secret", h[2].timestamp, h[2].body) {
				t.Error("the repeated webhook was not signed again")
			}
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := start(t, nil)
			f.status = tt.status
			f.script(fmt.Sprintf(`{"channel":%q,"webhooks":%s,"outcomes":[{"status":%q}]}`, tt.channel, tt.webhooks,
				map[string]string{"email": deferred, "sms": delivered}[tt.channel]))
			begin := time.Now()
			batch := batchOf(1, newBatch())
			batch.Content = content{Subject: "a", HTML: "b", Text: "c"}
			f.call("POST", "/v1/"+tt.channel+"/messages", batch)
			tt.check(t, f, begin)
		})
	}
}

func TestFate_CoversEveryResultAndRepeats(t *testing.T) {
	t.Parallel()
	const people = 20_000
	want := map[string][]string{
		"sms":   {"30003", "30005", "30006", "30007", "21610", delivered},
		"email": {"5.1.1", "5.2.2", "5.7.1", deferred, spamReport, delivered},
	}
	for name, results := range want {
		a, b := newChannel(name, 3), newChannel(name, 3)
		counts := map[string]int{}
		var fixed []string
		for i := range people {
			address := fmt.Sprint("person-", i)
			fate := a.fate(address, 0.1)
			if diff := cmp.Diff(fate, b.fate(address, 0.1), cmp.AllowUnexported(outcome{})); diff != "" {
				t.Fatalf("the same seed gave another fate: %s", diff)
			}
			last := fate[len(fate)-1]
			switch {
			case fate[0].status == deferred:
				counts[deferred]++
			case last.code != "":
				counts[last.code]++
			default:
				counts[last.status]++
			}
			if last.code == "30006" || last.code == "30005" || last.code == "5.1.1" {
				fixed = append(fixed, address)
			}
		}
		for _, r := range results {
			if counts[r] == 0 {
				t.Errorf("%s never produces %s", name, r)
			}
		}
		if bad := people - counts[delivered]; bad < people*8/100 || bad > people*12/100 {
			t.Errorf("%s: %d of %d went wrong, want about a tenth", name, bad, people)
		}
		for _, address := range fixed {
			if code := a.fate(address, 0.1)[0].code; code != "30006" && code != "30005" && code != "5.1.1" {
				t.Errorf("%s: the bad address %s became %q", name, address, code)
			}
		}
	}
}
