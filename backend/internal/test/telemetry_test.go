package test

import (
	"encoding/hex"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	logspb "go.opentelemetry.io/proto/otlp/collector/logs/v1"
	metricspb "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	tracepb "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	"google.golang.org/protobuf/proto"

	"smart-campaign-composer/internal/application/composer"
	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/test/testkit"
)

// span and record are what left a process over OTLP.
type span struct {
	name, trace, id, parent string
	links                   []string // trace IDs
	isFailed                bool
	attrs                   map[string]string
}

type record struct {
	text, trace string
	at          uint64
	attrs       map[string]string
}

// collector is an OTLP receiver that keeps everything.
type collector struct {
	URL string

	mu      sync.Mutex
	raw     strings.Builder
	spans   []span
	records []record
	metrics int
}

func attributes(list []*commonpb.KeyValue) map[string]string {
	all := map[string]string{}
	for _, a := range list {
		switch v := a.GetValue().GetValue().(type) {
		case *commonpb.AnyValue_StringValue:
			all[a.GetKey()] = v.StringValue
		case *commonpb.AnyValue_IntValue:
			all[a.GetKey()] = strconv.FormatInt(v.IntValue, 10)
		}
	}
	return all
}

func newCollector(t testing.TB) *collector {
	t.Helper()
	c := &collector{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err == nil {
			err = c.keep(r.URL.Path, body)
		}
		if err != nil {
			t.Errorf("otlp %s: %v", r.URL.Path, err)
		}
		w.Header().Set("Content-Type", "application/x-protobuf")
	}))
	t.Cleanup(func() { server.CloseClientConnections(); server.Close() })
	c.URL = server.URL
	return c
}

func (c *collector) keep(path string, body []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.raw.Write(body)
	switch path {
	case "/v1/metrics":
		c.metrics++
		return proto.Unmarshal(body, &metricspb.ExportMetricsServiceRequest{})
	case "/v1/traces":
		var request tracepb.ExportTraceServiceRequest
		if err := proto.Unmarshal(body, &request); err != nil {
			return err
		}
		for _, resource := range request.GetResourceSpans() {
			for _, scope := range resource.GetScopeSpans() {
				for _, s := range scope.GetSpans() {
					kept := span{
						name: s.GetName(), trace: hex.EncodeToString(s.GetTraceId()), id: hex.EncodeToString(s.GetSpanId()),
						parent: hex.EncodeToString(s.GetParentSpanId()), isFailed: s.GetStatus().GetCode() == 2, attrs: attributes(s.GetAttributes()),
					}
					for _, link := range s.GetLinks() {
						kept.links = append(kept.links, hex.EncodeToString(link.GetTraceId()))
					}
					c.spans = append(c.spans, kept)
				}
			}
		}
	case "/v1/logs":
		var request logspb.ExportLogsServiceRequest
		if err := proto.Unmarshal(body, &request); err != nil {
			return err
		}
		for _, resource := range request.GetResourceLogs() {
			for _, scope := range resource.GetScopeLogs() {
				for _, l := range scope.GetLogRecords() {
					c.records = append(c.records, record{
						text: l.GetBody().GetStringValue(), trace: hex.EncodeToString(l.GetTraceId()),
						at: l.GetTimeUnixNano(), attrs: attributes(l.GetAttributes()),
					})
				}
			}
		}
	}
	return nil
}

// find returns the spans of a campaign with this name.
func (c *collector) find(campaign, name string) []span {
	c.mu.Lock()
	defer c.mu.Unlock()
	var found []span
	for _, s := range c.spans {
		if s.name == name && s.attrs["campaign_id"] == campaign {
			found = append(found, s)
		}
	}
	return found
}

func (c *collector) logs(want func(record) bool) []record {
	c.mu.Lock()
	defer c.mu.Unlock()
	var found []record
	for _, r := range c.records {
		if want(r) {
			found = append(found, r)
		}
	}
	return found
}

// story lists the events of a campaign in their order.
func (c *collector) story(campaign string) []string {
	records := c.logs(func(r record) bool { return r.text == "campaign event" && r.attrs["campaign_id"] == campaign })
	slices.SortStableFunc(records, func(a, b record) int { return int(int64(a.at) - int64(b.at)) }) //nolint:gosec // a time
	names := make([]string, len(records))
	for i, r := range records {
		names[i] = r.attrs["event"]
	}
	return names
}

// observed is the api and two workers as processes of their own, with their real telemetry.
type observed struct {
	*stack
	*collector
	visitor *visitor
	stdout  *lockedBuffer
	ports   map[string]string // where each process serves /metrics
	refuse  atomic.Int32      // how many AI calls get no answer
	answers sync.Map          // kind to answer
}

func observe(t *testing.T, template testkit.Template, otlp string, env ...string) *observed {
	t.Helper()
	o := &observed{
		stack: newStack(t, stackOptions{template: template, noWorker: true}), stdout: &lockedBuffer{}, ports: map[string]string{},
	}
	if otlp == "" {
		o.collector = newCollector(t)
		otlp = o.URL
	}
	ai := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if o.refuse.Add(-1) >= 0 {
			w.Header().Set("Refusal", string(domain.AIUnavailable))
			return
		}
		if text, ok := o.answers.Load(strings.TrimPrefix(r.URL.Path, "/")); ok {
			w.Header().Set("Is-Answer", "yes")
			_, _ = io.WriteString(w, text.(string)) //nolint:forcetypeassert // only strings are stored
		}
	}))
	t.Cleanup(ai.Close)
	addr := freeAddr(t)
	o.provider.mu.Lock()
	o.provider.hook = "http://" + addr + "/webhooks"
	o.provider.mu.Unlock()
	o.provider.restart()
	o.addr = addr
	shared := append([]string{
		dbEnv + "=" + o.db.URL, valkeyEnv + "=" + testkit.ValkeyAddr(t), otlpEnv + "=" + otlp,
		aiEnv + "=" + ai.URL, sendEnv + "=" + o.provider.URL, addrEnv + "=" + addr,
	}, env...)
	for _, name := range []string{"api", "worker 1", "worker 2"} {
		o.ports[name] = freeAddr(t)
		role, _, _ := strings.Cut(name, " ")
		startSelfInto(t, o.stdout, role, append(shared, innerEnv+"="+o.ports[name])...)
	}
	testkit.Eventually(t, testWait, "all processes to serve", func() bool {
		connection, err := net.Dial("tcp", addr)
		if err != nil {
			return false
		}
		_ = connection.Close()
		return !slices.ContainsFunc(slices.Collect(maps.Values(o.ports)), func(port string) bool { return o.scrape(port) == "" })
	})
	o.visitor = newVisitor(t, addr)
	return o
}

func (*observed) scrape(addr string) string {
	response, err := http.Get("http://" + addr + "/metrics")
	if err != nil {
		return ""
	}
	defer func() { _ = response.Body.Close() }()
	body, _ := io.ReadAll(response.Body)
	return string(body)
}

// sum adds up a metric of all processes.
func (o *observed) sum(name string, labels ...string) (total int64) {
	for _, port := range o.ports {
		for line := range strings.Lines(o.scrape(port)) {
			if !strings.HasPrefix(line, name+"{") && !strings.HasPrefix(line, name+" ") ||
				slices.ContainsFunc(labels, func(l string) bool { return !strings.Contains(line, l) }) {
				continue
			}
			value, err := strconv.ParseFloat(line[strings.LastIndex(line, " ")+1:len(line)-1], 64)
			if err != nil {
				o.Fatalf("%q: %v", line, err)
			}
			total += int64(value)
		}
	}
	return total
}

// Values that exist nowhere else, so a single occurrence outside of the database is a leak.
const (
	secretPrompt = "Sepetinde ürün kalanlara gizlibahar kampanyası"
	secretPhone  = "+905017654321"
	secretEmail  = "gizli.alici@example.com"
	secretName   = "Zerafetnur"
)

// reach lets exactly n people get a message on each of the channels. The first one has unique data.
func (o *observed) reach(n int, channels ...domain.Channel) {
	testkit.Exec(o, o.db, "DELETE FROM address_blocks")
	testkit.Exec(o, o.db, "DELETE FROM customer_consents")
	testkit.Exec(o, o.db, `INSERT INTO customer_consents (customer_id, channel, allowed, updated_at)
		SELECT c.id, channel, true, now() FROM (SELECT id FROM customers ORDER BY id LIMIT $1) c, unnest($2::text[]) channel`, 2*n, channels)
	// The second half is too young for the rule. A rule that selects everybody would wait for an approval.
	testkit.Exec(o, o.db, `UPDATE customers SET birth_date = current_date - CASE WHEN id IN (SELECT id FROM customers ORDER BY id LIMIT $1)
		THEN 10000 ELSE 1000 END WHERE id IN (SELECT id FROM customers ORDER BY id LIMIT 2 * $1)`, n)
	testkit.Exec(o, o.db, "UPDATE customers SET phone = $1, email = $2, first_name = $3 WHERE id = (SELECT min(id) FROM customers)",
		secretPhone, secretEmail, secretName)
	o.answers.Store(string(domain.RuleGeneration), toJSON(o, ruleAnswer(o, func(a *composer.RuleAnswer) {
		a.Rule, a.Channels = composer.RuleGroups{All: allOf(number("age", domain.OpGte, 10)).All}, channels
	})))
	text, email := "Sepetindeki ürünler seni bekliyor", composer.Examples[0].Email
	email.Heading, email.Paragraphs = "Merhaba {{first_name}}", []string{"Ürünlerin seni bekliyor"}
	answer := composer.ContentAnswer{SMSText: &text}
	if slices.Contains(channels, domain.Email) {
		answer.Email = &email
	}
	o.answers.Store(string(domain.ContentGeneration), toJSON(o, answer))
}

func (o *observed) hasSecret(where, text string) {
	o.Helper()
	for _, secret := range []string{secretPrompt, "gizlibahar", secretPhone, strings.TrimPrefix(secretPhone, "+"), secretEmail, secretName, "seni bekliyor"} {
		if i := strings.Index(text, secret); i >= 0 {
			o.Errorf("%s holds %q: …%q…", where, secret, text[max(0, i-200):min(len(text), i+100)])
		}
	}
}

func TestTelemetry_StoryOfACampaign(t *testing.T) {
	t.Parallel()
	o := observe(t, testkit.Seeded, "")
	o.reach(500, domain.SMS)
	o.provider.scenario(domain.SMS, fields{"outcomes": []fields{{"address": secretPhone, "status": "failed", "error_code": "30006"}}})
	o.refuse.Store(1)
	v := o.visitor
	id := newKey()
	v.post("/campaigns", id, prompt(secretPrompt), http.StatusOK)
	v.mustLaunch(v.settled(id))
	v.reaches(id, "completed")

	want := []string{"created", "rule_ready", "content_ready", "launched", "recipients_prepared", "channel_completed", "completed"}
	isPause := func(event string) bool { return event == "channel_paused" } // a jump of the clock causes one
	testkit.Eventually(t, testWait, "the whole story", func() bool { return slices.Contains(o.story(id), "completed") })
	if got := slices.DeleteFunc(o.story(id), isPause); !slices.Equal(got, want) {
		t.Errorf("events %v, want %v", got, want)
	}

	// The people of a turn that sent nothing get another batch.
	sent := func() []span {
		return slices.DeleteFunc(o.find(id, "delivery.batch"), func(s span) bool {
			return s.attrs["outcome"] == string(domain.RateLimited) || s.attrs["outcome"] == string(domain.NotSent)
		})
	}
	testkit.Eventually(t, testWait, "the spans", func() bool { // a process sends them once a second
		return len(o.find(id, "ai.call")) >= 3 && len(o.find(id, "composer.create")) >= 1 && len(sent()) >= 5
	})
	calls := o.find(id, "ai.call")
	if len(calls) != 3 {
		t.Fatalf("%d ai calls, want 3: %+v", len(calls), calls)
	}
	// Every worker process sends its own spans, so they arrive in any order.
	attempt := func(n string) (found span) {
		for _, s := range calls {
			if s.attrs["kind"] == string(domain.RuleGeneration) && s.attrs["attempt"] == n {
				found = s
			}
		}
		return found
	}
	if first := attempt("1"); !first.isFailed || first.attrs["error_code"] != string(domain.AIUnavailable) {
		t.Errorf("the refused attempt: %+v", first)
	}
	if second := attempt("2"); second.isFailed || second.attrs["model"] != "remote" || second.attrs["finish_reason"] != "stop" {
		t.Errorf("the second attempt: %+v", second)
	}
	created := o.find(id, "composer.create")
	if len(created) != 1 || slices.ContainsFunc(calls, func(s span) bool { return s.trace != created[0].trace }) {
		t.Errorf("the request %+v is in another trace than its ai calls", created)
	}

	// One root span per batch, its trace is the batch, and the results point at it.
	batches := testkit.Query[[]string](t, o.db, "SELECT array_agg(DISTINCT replace(batch_id::text, '-', '')) FROM deliveries WHERE campaign_id = $1", id)
	spans := sent()
	if len(batches) != 5 || len(spans) != 5 {
		t.Fatalf("%d batches in the database, %d spans, want 5", len(batches), len(spans))
	}
	accepted := 0
	for _, s := range spans {
		if !slices.Contains(batches, s.trace) || strings.ReplaceAll(s.attrs["batch_id"], "-", "") != s.trace || s.parent != "" || len(s.links) != 1 {
			t.Errorf("batch span %+v", s)
		}
		n, _ := strconv.Atoi(s.attrs["accepted"])
		accepted += n
	}
	testkit.Eventually(t, testWait, "a result for everybody", func() bool {
		return total(o.find(id, "delivery.results"), "delivered")+total(o.find(id, "delivery.results"), "failed") == 500
	})
	results := o.find(id, "delivery.results")
	for _, s := range results {
		if len(s.links) != 1 || !slices.Contains(batches, s.links[0]) || s.trace == s.links[0] {
			t.Errorf("result span %+v", s)
		}
	}
	for status, n := range map[string]int{"delivered": total(results, "delivered"), "failed": total(results, "failed")} {
		if stored := testkit.Query[int](t, o.db, "SELECT sum(count) FROM campaign_stats WHERE campaign_id = $1 AND status = $2", id, status); stored != n {
			t.Errorf("%s: %d in the spans, %d in campaign_stats", status, n, stored)
		}
	}
	if accepted != 500 {
		t.Errorf("the batches tell of %d accepted people", accepted)
	}
}

// The results of a quick provider can be stored before the answer that accepted the people.
func TestTelemetry_ResultBeforeTheAnswerCountsAsAccepted(t *testing.T) {
	t.Parallel()
	o := observe(t, testkit.Seeded, "")
	o.reach(100, domain.SMS)
	o.provider.scenario(domain.SMS, fields{})
	v := o.visitor
	id := newKey()
	delivered := func() int {
		return testkit.Query[int](t, o.db, "SELECT count(*) FROM deliveries WHERE campaign_id = $1 AND status = 'delivered'", id)
	}
	o.provider.mu.Lock()
	o.provider.beforeAnswer = func() {
		for wait := time.Now().Add(5 * time.Second); delivered() < 100 && time.Now().Before(wait); {
			time.Sleep(20 * time.Millisecond)
		}
	}
	o.provider.mu.Unlock()
	v.post("/campaigns", id, prompt(secretPrompt), http.StatusOK)
	v.mustLaunch(v.settled(id))
	v.reaches(id, "completed")
	accepted := func() []span {
		return slices.DeleteFunc(o.find(id, "delivery.batch"), func(s span) bool { return s.attrs["outcome"] != string(domain.Accepted) })
	}
	testkit.Eventually(t, testWait, "the span of the batch", func() bool { return len(accepted()) == 1 })
	if got := accepted()[0].attrs; got["accepted"] != "100" || got["skipped"] != "0" {
		t.Errorf("accepted %s and skipped %s people, want 100 and 0", got["accepted"], got["skipped"])
	}
}

func total(spans []span, attribute string) (sum int) {
	for _, s := range spans {
		n, _ := strconv.Atoi(s.attrs[attribute])
		sum += n
	}
	return sum
}

// Everything goes wrong once while personal data passes through.
func TestTelemetry_HoldsNoPersonalData(t *testing.T) {
	t.Parallel()
	o := observe(t, testkit.Seeded, "")
	o.reach(300, domain.SMS, domain.Email)
	o.provider.scenario(domain.SMS, fields{
		"responses": []fields{
			{"status": 429, "retry_after": "1", "body": secretPhone}, {"status": 500, "body": secretPhone + secretName},
			{"status": 400, "body": `{"errors":[{"code":21211,"message":"` + secretPhone + ` is wrong","field":"$.to[0].address"}]}`},
			{"status": 400, "body": secretPhone},
		},
		"outcomes": []fields{{"address": secretPhone, "status": "failed", "error_code": "30006"}},
		"queries":  fields{"responses": []fields{{"status": 500, "body": secretPhone}}},
	})
	o.provider.scenario(domain.Email, fields{"outcomes": []fields{{"address": secretEmail, "status": "failed", "error_code": "5.1.1"}}})
	rule, _ := o.answers.Load(string(domain.RuleGeneration))
	v := o.visitor

	o.answers.Store(string(domain.RuleGeneration), `{"is_campaign": "`+secretPhone+secretEmail+secretName+`"}`)
	broken := newKey()
	v.post("/campaigns", broken, prompt(secretPrompt), http.StatusOK)
	if got := v.settled(broken); got.Failure == nil {
		t.Fatalf("a broken rule was accepted: %+v", got)
	}
	o.answers.Store(string(domain.RuleGeneration), rule)

	id := newKey()
	v.post("/campaigns", id, prompt(secretPrompt), http.StatusOK)
	ready := v.settled(id)
	// The database repeats the whole row, prompt included, in the details of this error.
	testkit.Exec(t, o.db, "ALTER TABLE campaigns ADD CONSTRAINT broken CHECK (status <> 'sending') NOT VALID")
	v.mustLaunch(ready)
	testkit.Eventually(t, testWait, "the preparation to fail", func() bool {
		return testkit.Query[int](t, o.db, "SELECT count(*) FROM river.river_job WHERE kind = 'recipients.prepare' AND cardinality(errors) > 0") == 1
	})
	testkit.Exec(t, o.db, "ALTER TABLE campaigns DROP CONSTRAINT broken")
	for path, body := range map[string]string{
		"sms": secretPhone, "email": `[{"msg":{"email":"` + secretEmail + `"}}]`,
	} {
		o.webhook(domain.Channel(path), body, time.Now())
	}
	response, err := http.Post("http://"+o.addr+"/webhooks/sms", "application/json", strings.NewReader(secretPhone))
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	testkit.Eventually(t, testWait, "the channel to recover from every error", func() bool {
		o.hurry()
		testkit.Exec(t, o.db, "UPDATE channel_state SET paused_until = now() WHERE paused_until > now()")
		return v.campaign(id).Status == "completed"
	})

	failures := func() []record {
		return o.logs(func(r record) bool { return r.text == "job failed" && r.attrs["kind"] == "recipients.prepare" })
	}
	testkit.Eventually(t, testWait, "the failed job in the log", func() bool { return len(failures()) > 0 })
	tried := testkit.Query[int](t, o.db, "SELECT cardinality(errors) FROM river.river_job WHERE kind = 'recipients.prepare'")
	if got := failures(); len(got) != tried || got[0].trace == "" || strings.Count(o.stdout.String(), `"msg":"job failed"`) != tried {
		t.Errorf("%d failed runs left %+v", tried, got)
	}
	if !slices.Contains(o.story(id), "channel_paused") {
		t.Errorf("no pause in the story: %v", o.story(id))
	}
	limits := o.logs(func(r record) bool {
		return r.text == "channel paused" && r.attrs["channel"] == "sms" && r.attrs["cause"] == string(domain.RateLimited)
	})
	if len(limits) == 0 {
		t.Error("the log of the channel does not tell of the 429")
	}
	for _, r := range limits {
		wait, err := time.ParseDuration(r.attrs["wait"])
		jitter, jitterErr := time.ParseDuration(r.attrs["jitter"])
		if err != nil || jitterErr != nil || wait < time.Second || jitter > wait/4 || r.attrs["failures"] == "" {
			t.Errorf("a pause without its numbers: %+v", r)
		}
	}

	o.mu.Lock()
	seen := o.metrics
	o.mu.Unlock()
	testkit.Eventually(t, testWait, "the metrics of all processes", func() bool {
		o.mu.Lock()
		defer o.mu.Unlock()
		return o.metrics >= seen+3
	})
	o.mu.Lock()
	o.hasSecret("otlp", o.raw.String())
	o.mu.Unlock()
	o.hasSecret("stdout", o.stdout.String())
	o.hasSecret("river", testkit.Query[string](t, o.db, "SELECT string_agg(errors::text || args::text || metadata::text, ' ') FROM river.river_job"))
	var pages strings.Builder
	for _, port := range o.ports {
		pages.WriteString(o.scrape(port))
	}
	o.hasSecret("/metrics", pages.String())
	checkMetrics(t, pages.String())
}

// checkMetrics compares /metrics with the list in spec §11.
func checkMetrics(t *testing.T, page string) {
	t.Helper()
	for what, name := range map[string]string{
		"sends by channel and reason": "scc_delivery_turns", "retries": "scc_delivery_retries", "429": `outcome="rate_limited"`,
		"unclear": `outcome="unknown"`, "waiting for a result": `status="provider_sent"`, "not verifiable and results of the check": "scc_delivery_results",
		"webhook delay": "scc_webhook_delay_seconds", "duplicate webhooks": "scc_webhook_events", "refused webhooks": "scc_webhook_requests",
		"cancelled channels": "scc_channels_cancelled", "closed addresses": "scc_addresses_closed", "possible duplicates": "scc_possible_duplicates",
		"recovered jobs": "scc_jobs_rescued", "restarted chains": "scc_chains_restarted", "waiting rows": "scc_deliveries_open",
		"oldest job": "scc_oldest_job_seconds", "provider time": "scc_provider_duration_seconds", "ai calls": "scc_ai_calls",
		"ai tokens": "scc_ai_tokens", "ai cost": "scc_ai_cost_usd", "recovered generations": "scc_generations_recovered",
		"valkey errors": "scc_valkey_errors", "pause of a channel": "scc_channel_paused_until_seconds", "failures in a row": "scc_channel_failures", "recovered sends": "scc_interrupted_batches",
	} {
		if !strings.Contains(page, name) {
			t.Errorf("%s: /metrics has no %s", what, name)
		}
	}
	allowed := []string{"channel", "status", "reason", "outcome", "operation", "cause", "source", "kind", "model", "direction", "by", "receipt", "le"}
	for _, line := range regexp.MustCompile(`(?m)^scc_.*$`).FindAllString(page, -1) {
		for _, label := range regexp.MustCompile(`[{,](\w+)="`).FindAllStringSubmatch(line, -1) {
			if !slices.Contains(allowed, label[1]) {
				t.Errorf("unexpected label in %s", line)
			}
		}
	}
	if id := regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-`).FindString(page); id != "" {
		t.Errorf("/metrics holds an id: %s", id)
	}
}

func TestTelemetry_BacklogIsCountedOnce(t *testing.T) {
	t.Parallel()
	o := observe(t, testkit.Seeded, "")
	o.pause(domain.SMS)
	o.addCampaign(people{domain.SMS: 1200})
	o.addCampaign(people{domain.SMS: 300})
	testkit.Eventually(t, testWait, "the api to read the database", func() bool {
		return o.sum("scc_deliveries_open", `channel="sms"`, `status="pending"`) > 0
	})
	if n, stored := o.sum("scc_deliveries_open", `status="pending"`), o.count("status = 'pending'"); n != int64(stored) || stored != 1500 {
		t.Errorf("the metric says %d, the database %d", n, stored)
	}
	testkit.Exec(t, o.db, "UPDATE channel_state SET consecutive_failures = 4 WHERE channel = 'sms'")
	testkit.Eventually(t, testWait, "the state of the channels", func() bool {
		return o.sum("scc_channel_failures", `channel="sms"`) == 4 && o.sum("scc_channel_paused_until_seconds", `channel="sms"`) > time.Now().Unix()
	})
}

func TestTelemetry_IdleSystemMakesNoTraces(t *testing.T) {
	t.Parallel()
	o := observe(t, testkit.Seeded, "", toggleEnv+"=yes")
	time.Sleep(3 * time.Second) // the request of the visitor leaves with the next export
	spans := func() []span {
		o.mu.Lock()
		defer o.mu.Unlock()
		return slices.Clone(o.spans)
	}
	before := len(spans())
	if before == 0 {
		t.Fatal("not even the first request was traced")
	}
	time.Sleep(time.Minute) // the promise itself
	if extra := spans()[before:]; len(extra) != 0 {
		t.Errorf("an idle minute made %d spans, such as %+v", len(extra), extra[0])
	}
}

func TestTelemetry_WorksWithoutACollector(t *testing.T) {
	t.Parallel()
	silent, err := net.Listen("tcp", "127.0.0.1:0") // accepts and never answers
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = silent.Close() })
	for name, endpoint := range map[string]string{"closed": "http://127.0.0.1:1", "silent": "http://" + silent.Addr().String()} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			o := observe(t, testkit.Seeded, endpoint)
			o.reach(150, domain.SMS)
			o.provider.scenario(domain.SMS, fields{})
			id := newKey()
			o.visitor.post("/campaigns", id, prompt(secretPrompt), http.StatusOK)
			o.visitor.mustLaunch(o.visitor.settled(id))
			o.visitor.reaches(id, "completed")
			o.hasSecret("stdout", o.stdout.String())
		})
	}
}
