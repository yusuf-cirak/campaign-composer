package test

import (
	"bytes"
	"encoding/json/v2"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"go.uber.org/zap"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/infrastructure/config"
	"smart-campaign-composer/internal/mockprovider"
	"smart-campaign-composer/internal/test/testkit"
)

// post is one send request as it reached the provider.
type post struct {
	at      time.Time
	channel domain.Channel
	status  int // zero when the caller left before the answer
	batches map[string]bool
	to      []string // delivery ids
}

// testProvider is the real mock provider. It notes every send request before the provider sees it.
type testProvider struct {
	testing.TB
	URL          string
	hook         string        // where the results go
	webhookDelay time.Duration // while a plan runs

	mu        sync.Mutex
	mock      *mockprovider.Server
	posts     []post
	questions int
	gate      chan struct{}
	// beforeAnswer runs after the provider took a request and before the caller hears about it.
	beforeAnswer func()
}

func startProvider(t testing.TB, webhookURL string) *testProvider {
	t.Helper()
	p := &testProvider{TB: t, hook: webhookURL}
	p.restart()
	server := httptest.NewServer(p)
	p.URL = server.URL
	t.Cleanup(func() { p.handler().Close(); server.CloseClientConnections(); server.Close() })
	return p
}

func (p *testProvider) handler() *mockprovider.Server {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.mock
}

// restart replaces the provider with one that remembers nothing. Results stay away until a scenario
// says otherwise.
func (p *testProvider) restart() {
	p.Helper()
	next := mockprovider.New(config.MockProvider{
		ProviderKey: config.NewSecret(testProviderKey), WebhookSecret: config.NewSecret(testWebhookSecret),
		WebhookURL: p.hook, WebhookDelay: p.webhookDelay,
	}, zap.NewNop())
	p.mu.Lock()
	old := p.mock
	p.mock = next
	p.mu.Unlock()
	if old != nil {
		old.Close()
	}
	for _, channel := range domain.Channels {
		p.scenario(channel, fields{"webhooks": fields{"drop": true}})
	}
}

// lookups tells how often somebody asked about a batch.
func (p *testProvider) lookups() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.questions
}

// scenario replaces the behavior of a channel.
func (p *testProvider) scenario(channel domain.Channel, script fields) {
	p.Helper()
	script["channel"] = channel
	answer := httptest.NewRecorder()
	p.handler().ServeHTTP(answer, httptest.NewRequest(http.MethodPost, "/admin/scenario", strings.NewReader(toJSON(p, script))))
	if answer.Code != http.StatusNoContent {
		p.Fatalf("scenario: %d %s", answer.Code, answer.Body)
	}
}

func (p *testProvider) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || !strings.HasPrefix(r.URL.Path, "/v1/") {
		if strings.HasPrefix(r.URL.Path, "/v1/") {
			p.mu.Lock()
			p.questions++
			p.mu.Unlock()
		}
		p.handler().ServeHTTP(w, r)
		return
	}
	arrived := time.Now()
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return
	}
	var parsed struct {
		To []struct {
			Tags map[string]string `json:"tags"`
		} `json:"to"`
	}
	_ = json.Unmarshal(body, &parsed)
	next := post{at: arrived, channel: domain.Channel(strings.Split(r.URL.Path, "/")[2]), batches: map[string]bool{}}
	for _, to := range parsed.To {
		next.to = append(next.to, to.Tags["delivery_id"])
		next.batches[to.Tags["batch_id"]] = true
	}
	p.mu.Lock()
	n, gate, beforeAnswer := len(p.posts), p.gate, p.beforeAnswer
	p.posts = append(p.posts, next)
	p.mu.Unlock()
	if gate != nil {
		select {
		case <-gate:
		case <-r.Context().Done():
			return
		}
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	p.handler().ServeHTTP(&statusWriter{ResponseWriter: w, note: func(status int) {
		if beforeAnswer != nil {
			beforeAnswer()
		}
		p.mu.Lock()
		defer p.mu.Unlock()
		p.posts[n].status = status
	}}, r)
}

type statusWriter struct {
	http.ResponseWriter
	note func(int)
}

func (w *statusWriter) WriteHeader(status int) {
	w.note(status)
	w.ResponseWriter.WriteHeader(status)
}

// hold keeps the requests from now on waiting. Every call of next lets one of them through.
func (p *testProvider) hold() (next func()) {
	gate := make(chan struct{})
	p.mu.Lock()
	defer p.mu.Unlock()
	p.gate = gate
	return func() {
		p.Helper()
		select {
		case gate <- struct{}{}:
		case <-time.After(testWait):
			p.Fatal("no request is waiting")
		}
	}
}

// open lets all requests through again.
func (p *testProvider) open() {
	p.mu.Lock()
	defer p.mu.Unlock()
	close(p.gate)
	p.gate = nil
}

func (p *testProvider) requests() []post {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]post(nil), p.posts...)
}

func (p *testProvider) waitForRequests(n int) []post {
	p.Helper()
	testkit.Eventually(p, testWait, "requests at the provider", func() bool { return len(p.requests()) >= n })
	return p.requests()
}

// message is what one person received.
type message struct {
	Channel    domain.Channel    `json:"channel"`
	Address    string            `json:"address"`
	Subject    string            `json:"subject"`
	Text       string            `json:"text"`
	Tags       map[string]string `json:"tags"`
	Status     string            `json:"status"`
	AcceptedAt time.Time         `json:"accepted_at"`
}

func (p *testProvider) messages() []message {
	p.Helper()
	answer := httptest.NewRecorder()
	p.handler().ServeHTTP(answer, httptest.NewRequest(http.MethodGet, "/admin/received", nil))
	var list []message
	if err := json.Unmarshal(answer.Body.Bytes(), &list); err != nil {
		p.Fatal(err)
	}
	return list
}

// sending writes a campaign that is being sent to so many people per channel, and wakes its channels.
func (s *stack) sending(people map[domain.Channel]int) string {
	s.Helper()
	id := s.addCampaign(people)
	for channel := range people {
		if _, err := s.store().WakeChannel(s.Context(), channel); err != nil {
			s.Fatal(err)
		}
	}
	return id
}

func (s *stack) addCampaign(people map[domain.Channel]int) string {
	s.Helper()
	id := newKey()
	testkit.Exec(s, s.db, `INSERT INTO campaigns (id, owner_id, prompt, status, brief, rule, channels, recipient_counts,
			sms_text, email_content, unique_recipient_count, launched_at, expanded_at)
		VALUES ($1, uuidv7(), 'test', 'sending', '{}', '{"everyone": true, "all": []}', '{sms,email}', '{}', 'Sepetin bekliyor',
			'{"subject": "Sepetin bekliyor", "heading": "Merhaba {{first_name}}", "paragraphs": ["Seni bekliyoruz"], "button_text": "Sepete git"}',
			0, now(), now())`, id)
	for channel, n := range people {
		testkit.Exec(s, s.db, "INSERT INTO campaign_channels (campaign_id, channel, status, target_count) VALUES ($1, $2, 'sending', $3)", id, channel, n)
		added := testkit.Exec(s, s.db, `INSERT INTO deliveries (campaign_id, customer_id, channel, status)
			SELECT $1, customer_id, channel, 'pending' FROM customer_consents WHERE channel = $2 AND allowed ORDER BY customer_id LIMIT $3`, id, channel, n)
		if added != int64(n) {
			s.Fatalf("only %d people allow %s", added, channel)
		}
		testkit.Exec(s, s.db, "INSERT INTO campaign_stats (campaign_id, channel, status, count) VALUES ($1, $2, 'pending', $3)", id, channel, n)
	}
	return id
}

// pause stops channels for longer than any test.
func (s *stack) pause(channels ...domain.Channel) {
	s.Helper()
	testkit.Exec(s, s.db, "UPDATE channel_state SET pause_reason = 'unavailable', paused_until = now() + interval '1 hour' WHERE channel = ANY($1)", channels)
}

// waitForStatus waits until all deliveries of a campaign have the status.
func (s *stack) waitForStatus(id string, status domain.DeliveryStatus) {
	s.Helper()
	testkit.Eventually(s, 2*testWait, "all deliveries to be "+string(status), func() bool {
		return testkit.Query[bool](s, s.db, "SELECT coalesce(bool_and(status = $2), false) FROM deliveries WHERE campaign_id = $1", id, status)
	})
}

// checkSending is the common end of every test (spec §12).
func (s *stack) checkSending() {
	s.Helper()
	if s.Failed() { // say what went wrong inside
		shown := 0
		for line := range strings.Lines(s.logged.String()) {
			if (strings.Contains(line, `"L":"ERROR"`) || strings.Contains(line, `"L":"WARN"`)) && shown < 10 {
				s.Log(line)
				shown++
			}
		}
		return
	}
	s.checkCounters()
	if n := testkit.Query[int](s, s.db, `SELECT count(*) FROM campaign_channels c WHERE c.status = 'sending'
		AND EXISTS (SELECT 1 FROM deliveries d WHERE d.campaign_id = c.campaign_id AND d.channel = c.channel AND d.status = 'pending')
		AND NOT EXISTS (SELECT 1 FROM river.river_job j WHERE j.kind = 'delivery.send' AND j.finalized_at IS NULL AND j.args->>'channel' = c.channel)`); n != 0 {
		s.Errorf("%d channels have people waiting but no job", n)
	}
	if n := testkit.Query[int](s, s.db, `SELECT count(*) FROM campaign_channels c WHERE c.status = 'sending' AND NOT EXISTS (SELECT 1 FROM deliveries d
		WHERE d.campaign_id = c.campaign_id AND d.channel = c.channel AND (d.status IN ('pending', 'sending', 'unknown') OR d.channel = 'sms' AND d.status = 'provider_sent'))`); n != 0 {
		s.Errorf("%d channels are open with nothing left to do", n)
	}
	allowed := max(s.options.messagesPerPerson, 1)
	got := map[string]int{}
	var ids []string
	var times []time.Time
	for _, m := range s.provider.messages() {
		id := m.Tags["delivery_id"]
		if got[id]++; got[id] == allowed+1 {
			s.Errorf("delivery %s was accepted more than %d times", id, allowed)
		}
		ids, times = append(ids, id), append(times, m.AcceptedAt)
	}
	if n := testkit.Query[int](s, s.db, `SELECT count(*) FROM unnest($1::uuid[], $2::timestamptz[]) AS m(id, at)
		JOIN deliveries d ON d.id = m.id JOIN customer_consents k ON k.customer_id = d.customer_id AND k.channel = d.channel
		WHERE NOT k.allowed AND k.updated_at < m.at - interval '0.5 seconds'`, ids, times); n != 0 {
		s.Errorf("%d messages went to people without consent", n)
	}
}
