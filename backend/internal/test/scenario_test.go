package test

import (
	"bufio"
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"smart-campaign-composer/internal/application/composer"
	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/infrastructure/bootstrap"
	"smart-campaign-composer/internal/infrastructure/config"
	"smart-campaign-composer/internal/infrastructure/llm"
	"smart-campaign-composer/internal/scenario"
	"smart-campaign-composer/internal/test/testkit"

	"go.uber.org/zap"
)

// runnerEnv holds the runner's settings when it is a process of its own.
const runnerEnv = "SCC_TEST_RUNNER"

type runnerSettings struct {
	Addr, AI, DB, API, Provider, Gate, Grafana, Dir string
	Settle                                          int // seconds
}

func runRunner(ctx context.Context, s runnerSettings, log *zap.Logger) error {
	r, err := scenario.New(ctx, config.Runner{
		HTTPAddr: s.Addr, AIAddr: s.AI, DatabaseURL: config.NewSecret(s.DB), APIURL: s.API,
		ProviderURL: s.Provider, GateURL: s.Gate, GrafanaURL: s.Grafana, GrafanaPort: 3300, RunsDir: s.Dir, SettleTime: time.Duration(s.Settle) * time.Second,
	}, log)
	if err != nil {
		return err
	}
	defer r.Close()
	return bootstrap.Run(ctx, r.Serve, r.ServeAI, r.Play)
}

// fakeGate stands in for Docker. It notes what it was asked for.
type fakeGate struct {
	URL   string
	mu    sync.Mutex
	asked []string
	// isBlind: there is no Docker.
	isBlind bool
	died    time.Time // of the only Valkey, which is back a moment later
}

func startFakeGate(t testing.TB) *fakeGate {
	g := &fakeGate{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		defer g.mu.Unlock()
		if r.Method == http.MethodPost {
			g.asked = append(g.asked, r.URL.Path)
			if r.URL.Path == "/kill" {
				g.died = time.Now()
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		containers := []fields{}
		if !g.died.IsZero() {
			isBack := time.Since(g.died) > time.Second
			containers = append(containers, fields{"service": "valkey", "id": "v", "is_running": isBack, "is_healthy": isBack,
				"started_at": g.died.Add(time.Second), "died_at": g.died})
		}
		_ = json.MarshalWrite(w, fields{"is_docker_available": !g.isBlind, "containers": containers})
	}))
	t.Cleanup(server.Close)
	g.URL = server.URL
	return g
}

// fakeGrafana keeps annotations as the real one does: the same request twice makes two of them.
type fakeGrafana struct {
	URL string
	// hangs: it takes requests and never answers.
	hangs atomic.Bool
	mu    sync.Mutex
	marks []grafanaMark
}

type grafanaMark struct {
	ID      int      `json:"id"`
	Time    int64    `json:"time"`
	TimeEnd int64    `json:"timeEnd"`
	Tags    []string `json:"tags"`
	Text    string   `json:"text"`
}

func startFakeGrafana(t testing.TB) *fakeGrafana {
	g := &fakeGrafana{}
	isLost := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var next grafanaMark
		body, err := io.ReadAll(r.Body) // a request that is not read to its end never notices that the client left
		if err != nil || r.Method != http.MethodGet && json.Unmarshal(body, &next) != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if g.hangs.Load() {
			<-r.Context().Done()
			return
		}
		g.mu.Lock()
		defer g.mu.Unlock()
		switch r.Method {
		case http.MethodGet:
			found := slices.DeleteFunc(slices.Clone(g.marks), func(m grafanaMark) bool {
				return slices.ContainsFunc(r.URL.Query()["tags"], func(tag string) bool { return !slices.Contains(m.Tags, tag) })
			})
			_ = json.MarshalWrite(w, found)
		case http.MethodPost:
			next.ID = len(g.marks) + 1
			g.marks = append(g.marks, next)
			if !isLost { // the first one is written, but its answer gets lost
				isLost = true
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			_ = json.MarshalWrite(w, fields{"id": next.ID})
		case http.MethodPatch:
			var id int
			_, _ = fmt.Sscanf(r.URL.Path, "/api/annotations/%d", &id)
			next.ID = id
			g.marks[id-1] = next
			_ = json.MarshalWrite(w, fields{})
		}
	}))
	t.Cleanup(server.Close)
	g.URL = server.URL
	return g
}

// drawn returns the marks by their text and fails when one of them exists twice.
func (g *fakeGrafana) drawn(t testing.TB) map[string]grafanaMark {
	t.Helper()
	g.mu.Lock()
	defer g.mu.Unlock()
	list := map[string]grafanaMark{}
	for _, m := range g.marks {
		if _, isTwice := list[m.Text]; isTwice {
			t.Errorf("%q is drawn twice", m.Text)
		}
		list[m.Text] = m
	}
	return list
}

func (g *fakeGate) requests() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.asked)
}

// scenarioStack is the application with a runner next to it.
type scenarioStack struct {
	*stack
	gate     *fakeGate
	grafana  *fakeGrafana
	settings runnerSettings
}

func newScenarioStack(t *testing.T, o stackOptions) *scenarioStack {
	t.Helper()
	ai := freeAddr(t)
	free, err := llm.NewScenario(t.Context(), "http://"+ai, testPolicy, zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(free.Close)
	usual := o.ai
	if usual == nil {
		usual = llm.Mock{}
	}
	o.template, o.ai = testkit.Seeded, llm.Router{Usual: usual, Scenario: free}
	o.retryWaits = []time.Duration{5 * time.Second, 10 * time.Second, 20 * time.Second} // the runner knows the real ones
	s := &scenarioStack{stack: newStack(t, o), gate: startFakeGate(t), grafana: startFakeGrafana(t)}
	for _, channel := range domain.Channels {
		s.provider.scenario(channel, fields{"webhooks": fields{"delay_ms": 10}})
	}
	s.settings = runnerSettings{
		Addr: freeAddr(t), AI: ai, DB: s.db.URL, API: "http://" + s.addr, Provider: s.provider.URL,
		Gate: s.gate.URL, Grafana: s.grafana.URL, Dir: t.TempDir(), Settle: 480,
	}
	return s
}

// shrink leaves so few people with consent that a run takes seconds.
func (s *scenarioStack) shrink() {
	s.Helper()
	testkit.Exec(s, s.db, `UPDATE customer_consents SET allowed = false WHERE (customer_id, channel) NOT IN (
		SELECT customer_id, channel FROM (SELECT k.customer_id, k.channel, row_number() OVER (PARTITION BY k.channel ORDER BY k.customer_id) AS n
			FROM customer_consents k WHERE k.allowed AND EXISTS (SELECT 1 FROM customer_behaviors b WHERE b.customer_id = k.customer_id
				AND b.behavior_type = 'purchase' AND b.occurred_at > now() - interval '80 days')) few WHERE n <= 250)`)
}

// startRunner runs it in this process until the end of the test.
func (s *scenarioStack) startRunner() (stop func()) {
	s.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- runRunner(ctx, s.settings, s.log) }()
	stop = sync.OnceFunc(func() {
		cancel()
		if err := <-done; err != nil {
			s.Error(err)
		}
	})
	s.Cleanup(stop)
	s.waitForRunner()
	return stop
}

func (s *scenarioStack) waitForRunner() {
	s.Helper()
	testkit.Eventually(s, testWait, "the runner", func() bool {
		response, err := http.Get("http://" + s.settings.Addr + "/api/scenario/runs")
		if err != nil {
			return false
		}
		_ = response.Body.Close()
		return response.StatusCode == http.StatusOK
	})
}

// at lets the same browser talk to the runner.
func (s *scenarioStack) at(v *visitor) *visitor {
	return &visitor{TB: v.TB, client: v.client, base: "http://" + s.settings.Addr + "/api/scenario"}
}

type runState struct {
	ID         string  `json:"id"`
	Status     string  `json:"status"`
	Reason     string  `json:"reason"`
	Result     string  `json:"result"`
	WaitingFor string  `json:"waiting_for"`
	CampaignID *string `json:"campaign_id"`
	Numbers    *struct {
		Channels []struct {
			Channel domain.Channel
			Status  string
			Target  int64
			Counts  map[string]int64
		}
	}
	Events   []struct{ Source, Kind, Channel string }
	Promises []struct {
		Promise, Fault, Result     string
		Reason                     string
		Checked, Broken, Undecided int
		Groups                     []struct {
			Name  string
			Count int
			Items []struct{ Delivery string }
		}
	}
}

// keptAll reports every promise that the run did not prove.
func (r runState) keptAll(t testing.TB) {
	t.Helper()
	if r.Status != "finished" || r.Reason != "" || r.Result != "kept" || len(r.Promises) < 5 {
		t.Errorf("the run is %s %s %s", r.Status, r.Reason, r.Result)
	}
	for _, p := range r.Promises {
		if p.Result != "kept" {
			t.Errorf("%s", toJSON(t, p))
		}
	}
}

func parseRun(t testing.TB, body string) runState {
	t.Helper()
	var s runState
	if err := json.Unmarshal([]byte(body), &s, json.MatchCaseInsensitiveNames(true)); err != nil {
		t.Fatalf("%v: %s", err, body)
	}
	return s
}

func (r runState) has(kind string) (n int) {
	for _, e := range r.Events {
		if e.Kind == kind {
			n++
		}
	}
	return n
}

func (s *scenarioStack) begin(v *visitor, faults ...fields) string {
	s.Helper()
	id := newKey()
	s.at(v).post("/runs", "", fields{"id": id, "faults": append([]fields{}, faults...)}, http.StatusOK)
	return id
}

func (s *scenarioStack) run(v *visitor, id string) runState {
	s.Helper()
	return parseRun(s, s.at(v).get("/runs/"+id, http.StatusOK))
}

func (s *scenarioStack) ended(v *visitor, id string, within time.Duration) (last runState) {
	s.Helper()
	s.Cleanup(func() {
		if last.Status == "running" {
			s.Logf("the run stands at %s", toJSON(s, last))
		}
	})
	testkit.Eventually(s, within, "the run to end", func() bool {
		last = s.run(v, id)
		return last.Status != "running"
	})
	return last
}

func TestScenario_RunSendsItsCampaignInLiveMode(t *testing.T) {
	t.Parallel()
	real, server := liveAI(t, zap.NewNop(), ruleOrTexts(t, composer.Examples[0]))
	s := newScenarioStack(t, stackOptions{isLive: true, ai: real})
	s.settings.Grafana = "http://127.0.0.1:1"
	stop := s.startRunner()
	v := s.visitor()
	id := s.begin(v)
	got := s.ended(v, id, 4*time.Minute)
	if got.Status != "finished" || got.Reason != "" || got.CampaignID == nil {
		t.Fatalf("%s", toJSON(t, got))
	}
	got.keptAll(t)
	for _, c := range got.Numbers.Channels {
		want := map[domain.Channel]int64{domain.SMS: 3000, domain.Email: 5000}[c.Channel]
		if c.Target != want || c.Counts["delivered"] != want {
			t.Errorf("%s: %s", c.Channel, toJSON(t, c))
		}
	}
	for kind, want := range map[string]int{"run_started": 1, "campaign_ready": 1, "launched": 1, "channel_ended": 2,
		"promises_checked": 1, "run_ended": 1} {
		if n := got.has(kind); n != want {
			t.Errorf("%d events %s, want %d", n, kind, want)
		}
	}
	if reserved, spent := s.budget(); len(server.Requests()) != 0 || reserved != 0 || spent != 0 {
		t.Errorf("%d requests to the real ai, %v reserved, %v spent", len(server.Requests()), reserved, spent)
	}
	if list := v.get("/campaigns", http.StatusOK); !strings.Contains(list, *got.CampaignID) {
		t.Error("the campaign is not in the list of the browser that started the run")
	}
	if other := s.run(s.visitor(), id); other.Status != "finished" || other.CampaignID != nil {
		t.Errorf("another browser sees %s", toJSON(t, other))
	}

	s.checkRunFile(id)
	stop()
	s.startRunner()
	if again := s.run(v, id); toJSON(t, again) != toJSON(t, got) {
		t.Errorf("after a restart: %s", toJSON(t, again))
	}
}

// checkRunFile looks for everything that a run must not keep.
func (s *scenarioStack) checkRunFile(id string) {
	s.Helper()
	raw, err := os.ReadFile(filepath.Join(s.settings.Dir, id+".jsonl"))
	if err != nil {
		s.Fatal(err)
	}
	secrets := testkit.Query[[]string](s, s.db, `SELECT array_agg(DISTINCT v) FROM customers,
		LATERAL unnest(ARRAY[phone, email, '"' || first_name || '"', '"' || last_name || '"']) v WHERE length(v) > 4`)
	secrets = append(secrets, testkit.Query[string](s, s.db, "SELECT owner_id::text FROM campaigns LIMIT 1"))
	for _, secret := range secrets {
		if strings.Contains(string(raw), secret) {
			s.Errorf("the file of the run holds %q", secret)
		}
		if strings.Contains(s.logged.String(), secret) {
			s.Errorf("the log holds %q", secret)
			break
		}
	}
}

func TestScenario_RefusesForeignPages(t *testing.T) {
	t.Parallel()
	s := newScenarioStack(t, stackOptions{noWorker: true})
	s.startRunner()
	_, port, _ := strings.Cut(s.settings.Addr, ":")
	for name, tt := range map[string]struct {
		host, origin string
		status       int
	}{
		"own page":                     {"localhost:" + port, "http://localhost:" + port, http.StatusNotFound},
		"no page":                      {"web", "", http.StatusNotFound},
		"foreign origin":               {"localhost:" + port, "https://evil.example", http.StatusForbidden},
		"other port":                   {"localhost:" + port, "http://localhost:1", http.StatusForbidden},
		"sandboxed page":               {"localhost:" + port, "null", http.StatusForbidden},
		"foreign host with own origin": {"evil.example:" + port, "http://evil.example:" + port, http.StatusForbidden},
	} {
		for _, method := range []string{http.MethodPost, http.MethodGet} {
			path := "/api/scenario/runs/" + newKey()
			if method == http.MethodPost {
				path += "/stop"
			}
			request, err := http.NewRequest(method, "http://"+s.settings.Addr+path, nil)
			if err != nil {
				t.Fatal(err)
			}
			request.Host = tt.host
			if tt.origin != "" {
				request.Header.Set("Origin", tt.origin)
			}
			response, err := http.DefaultClient.Do(request)
			if err != nil {
				t.Fatal(err)
			}
			_ = response.Body.Close()
			if response.StatusCode != tt.status {
				t.Errorf("%s, %s: %d, want %d", name, method, response.StatusCode, tt.status)
			}
		}
	}
}

func TestScenario_OneRunAtATime(t *testing.T) {
	t.Parallel()
	s := newScenarioStack(t, stackOptions{})
	s.shrink()
	// The oldest of these has to make room.
	for i := range 100 {
		old := newKey()
		line := toJSON(t, fields{"at": time.Now().Add(time.Duration(i-200) * time.Hour), "start": fields{"run": old, "campaign": newKey(), "preset": ""}})
		end := toJSON(t, fields{"at": time.Now(), "end": fields{"status": "finished"}})
		if err := os.WriteFile(filepath.Join(s.settings.Dir, old+".jsonl"), []byte(line+"\n"+end+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s.startRunner()
	v := s.visitor()
	runner := s.at(v)
	runner.post("/runs", "", fields{"id": "x"}, http.StatusBadRequest)
	stranger := &visitor{TB: t, client: http.DefaultClient, base: runner.base}
	stranger.post("/runs", "", fields{"id": newKey()}, http.StatusBadRequest)

	busy := s.addCampaign(people{domain.SMS: 5})
	if body := runner.post("/runs", "", fields{"id": newKey()}, http.StatusConflict); !strings.Contains(body, "campaign_active") {
		t.Error(body)
	}
	if meta := runner.get("/meta", http.StatusOK); !strings.Contains(meta, `"blocker":"campaign_active"`) {
		t.Error(meta)
	}
	// The email of a completed campaign may still wait for its results.
	testkit.Exec(t, s.db, "UPDATE deliveries SET status = 'provider_sent', batch_id = uuidv7(), provider_sent_at = now(), next_check_at = now() + interval '1 hour' WHERE campaign_id = $1", busy)
	testkit.Exec(t, s.db, "UPDATE campaign_stats SET status = 'provider_sent' WHERE campaign_id = $1", busy)
	testkit.Exec(t, s.db, "UPDATE campaign_channels SET status = 'completed', finished_at = now() WHERE campaign_id = $1", busy)
	testkit.Exec(t, s.db, "UPDATE campaigns SET status = 'completed', finished_at = now() WHERE id = $1", busy)

	id := newKey()
	var wg sync.WaitGroup
	for range 5 { // a double click
		wg.Go(func() {
			if r := runner.send(http.MethodPost, "/runs", "", fields{"id": id}); r.status != http.StatusOK {
				t.Errorf("%d %s", r.status, r.body)
			}
		})
	}
	wg.Wait()
	if body := runner.post("/runs", "", fields{"id": newKey()}, http.StatusConflict); !strings.Contains(body, "run_active") {
		t.Error(body)
	}
	if got := s.ended(v, id, 2*testWait); got.Status != "finished" || got.Reason != "" {
		t.Errorf("%s", toJSON(t, got))
	}
	if n := testkit.Query[int](t, s.db, "SELECT count(*) FROM campaigns WHERE prompt = $1", composer.Scenario.Prompt); n != 1 {
		t.Errorf("%d campaigns", n)
	}
	runner.post("/runs", "", fields{"id": id}, http.StatusOK)
	runner.post("/runs/"+id+"/stop", "", fields{}, http.StatusConflict)
	files, err := os.ReadDir(s.settings.Dir)
	if err != nil || len(files) != 100 {
		t.Errorf("%d files are kept, %v", len(files), err)
	}
}

func TestScenario_StopCleansUp(t *testing.T) {
	t.Parallel()
	s := newScenarioStack(t, stackOptions{})
	s.startRunner()
	v := s.visitor()
	id := s.begin(v)
	testkit.Eventually(t, testWait, "the sending to begin", func() bool { return len(s.provider.requests()) > 0 })
	s.at(v).post("/runs/"+id+"/stop", "", fields{}, http.StatusOK)
	got := s.ended(v, id, testWait)
	if got.Status != "stopped" || got.Result != "" || len(got.Promises) != 0 || !slices.Equal(s.gate.requests(), []string{"/open"}) {
		t.Errorf("%s, the gate was asked %v", toJSON(t, got), s.gate.requests())
	}
	testkit.Eventually(t, testWait, "the cancelled campaign to end", func() bool { return s.visitorStatus(*got.CampaignID) == "completed" })
	if n := testkit.Query[int](t, s.db, "SELECT count(*) FROM campaign_channels WHERE status = 'cancelled' AND cancel_reason = 'user'"); n != 2 {
		t.Errorf("%d channels cancelled", n)
	}
	if plan := s.plan(); strings.Contains(plan, `"is_running":true`) {
		t.Errorf("the plan still runs: %s", plan)
	}
}

// A run that does not come to rest is judged with what is missing, and then cleaned up.
func TestScenario_LostPatienceBreaksPromises(t *testing.T) {
	t.Parallel()
	s := newScenarioStack(t, stackOptions{})
	s.shrink()
	s.settings.Settle = 10
	s.startRunner()
	v := s.visitor()
	s.pause(domain.Email)
	id := s.begin(v)
	got := s.ended(v, id, testWait)
	results := map[string]string{}
	for _, p := range got.Promises {
		results[p.Promise] = p.Result
		if p.Promise == "nobody_lost" && (p.Broken < 100 || p.Groups[0].Name != "lost" || p.Groups[0].Count != p.Broken || len(p.Groups[0].Items) != 50) {
			t.Errorf("%s", toJSON(t, p))
		}
	}
	want := map[string]string{
		"nobody_lost": "broken", "no_second_message": "kept", "numbers_match": "kept", "consent_respected": "kept",
		"within_speed": "kept", "completes_itself": "broken",
	}
	if got.Status != "finished" || got.Reason != "time_limit" || got.Result != "broken" || !maps.Equal(results, want) {
		t.Errorf("%s", toJSON(t, got))
	}
	if !slices.Equal(s.gate.requests(), []string{"/open"}) || strings.Contains(s.plan(), `"is_running":true`) {
		t.Errorf("the gate was asked %v, the plan is %s", s.gate.requests(), s.plan())
	}
	testkit.Eventually(t, testWait, "the cancelled campaign to end", func() bool { return s.visitorStatus(*got.CampaignID) == "completed" })
}

func faultOf(kind string, channel domain.Channel, at, seconds int) fields {
	return fields{"id": kind + string(channel), "kind": kind, "channel": channel, "at": at, "seconds": seconds}
}

func TestScenario_FaultsKeepTheirPromises(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		faults []fields
		events map[string]int
		most   int // messages per person
	}{
		"people": {[]fields{
			faultOf("phone_off", domain.SMS, 0, 0), faultOf("landline", domain.SMS, 0, 0), faultOf("stop", domain.SMS, 0, 0),
			faultOf("refused_people", domain.SMS, 0, 0), faultOf("unknown_error", domain.Email, 0, 0),
			faultOf("spam", domain.Email, 0, 0), faultOf("consent_closed", domain.Email, 5, 0), faultOf("approved_again", "", 2, 0),
		}, map[string]int{"fault_started": 8, "first_effect": 6, "fault_ended": 0}, 4},
		"answers": {[]fields{
			faultOf("rate_limited", domain.SMS, 0, 30), faultOf("webhook_duplicate", domain.SMS, 0, 60),
			faultOf("unavailable", domain.Email, 0, 30), faultOf("webhook_shuffled", domain.Email, 0, 60),
		}, map[string]int{"fault_started": 4, "first_effect": 4, "resumed": 2}, 1},
		"connection": {[]fields{
			faultOf("connection_lost", domain.SMS, 0, 30), faultOf("connection_lost", domain.Email, 0, 30),
		}, map[string]int{"fault_started": 2, "first_effect": 2, "asked": 2}, 1},
		"silence": {[]fields{
			faultOf("no_reply", domain.SMS, 0, 30), faultOf("webhook_late", domain.SMS, 0, 60),
			faultOf("unauthorized", domain.Email, 0, 30), faultOf("webhook_lost", domain.Email, 0, 300),
		}, map[string]int{"fault_started": 4, "first_effect": 4, "resumed": 1, "asked": 2}, 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newScenarioStack(t, stackOptions{messagesPerPerson: tt.most})
			s.shrink()
			s.startRunner()
			v := s.visitor()
			id := s.begin(v, tt.faults...)
			got := s.ended(v, id, 5*time.Minute)
			got.keptAll(t)
			for kind, want := range tt.events {
				if n := got.has(kind); n != want {
					t.Errorf("%d events %s, want %d", n, kind, want)
				}
			}
			testkit.Eventually(t, testWait, "a mark for every fault and every return", func() bool {
				return len(s.grafana.drawn(t)) == len(tt.faults)+tt.events["resumed"]
			})
			if m, isDrawn := s.grafana.drawn(t)["SMS: 429, yavaşla"]; name == "answers" && (!isDrawn || (m.TimeEnd-m.Time+500)/1000 != 30) {
				t.Errorf("a fault of 30 seconds is drawn as %+v", m)
			}
			s.checkRunFile(id)
		})
	}
}

// The runner reads two seconds late here. A complaint is the last thing that arrives, so a run that trusts
// an old reading ends or judges before the consent is closed, or forgets what the provider did last.
func TestScenario_OldReadingsDoNotJudge(t *testing.T) {
	t.Parallel()
	for late, isHeld := range map[string]bool{"customer_consents": false, "deliveries": true, "provider": false} {
		t.Run(late, func(t *testing.T) {
			t.Parallel()
			s := newScenarioStack(t, stackOptions{})
			s.shrink()
			testkit.Exec(t, s.db, `UPDATE customer_consents SET allowed = false WHERE allowed AND (customer_id, channel) NOT IN (
				SELECT customer_id, channel FROM (SELECT customer_id, channel, row_number() OVER (PARTITION BY channel ORDER BY customer_id) AS n
					FROM customer_consents WHERE allowed) few WHERE n <= 50)`)
			if late == "provider" {
				s.settings.Provider = latePlan(t, s.provider.URL)
			} else {
				testkit.Exec(t, s.db, "CREATE SCHEMA late")
				testkit.Exec(t, s.db, "CREATE VIEW late."+late+" AS SELECT t.* FROM public."+late+" t, pg_sleep(2)")
				s.settings.DB += "?search_path=late,public"
			}
			if isHeld {
				s.provider.webhookDelay = 4 * time.Second // longer than the runner's readings are apart
				s.provider.restart()
			}
			s.startRunner()
			v := s.visitor()
			id := s.begin(v, faultOf("spam", domain.Email, 0, 0))
			if isHeld { // the complaint is stored, but nobody can apply it
				testkit.Eventually(t, time.Minute, "the campaign to be sent", func() bool {
					// A result stored while the job ends waits for the periodic one, and the complaint could overtake it.
					if err := s.store().WakeResults(t.Context()); err != nil {
						t.Error(err)
					}
					return testkit.Query[bool](t, s.db, "SELECT EXISTS (SELECT 1 FROM campaigns WHERE status = 'completed' AND launched_at > now() - interval '1 minute')")
				})
				release := s.hold("SELECT 1 FROM customer_consents WHERE channel = 'email' FOR UPDATE")
				testkit.Eventually(t, time.Minute, "a few readings during the wait", func() bool {
					return testkit.Query[bool](t, s.db, "SELECT EXISTS (SELECT 1 FROM webhook_events WHERE status = 'spamreport' AND processed_at IS NULL AND received_at < now() - interval '6 seconds')")
				})
				if waits := s.run(v, id).WaitingFor; waits != "results" {
					t.Errorf("the run waits for %q although a complaint is not applied", waits)
				}
				release()
			}
			got := s.ended(v, id, 2*time.Minute)
			got.keptAll(t)
			for _, kind := range []string{"fault_started", "first_effect"} {
				if n := got.has(kind); n != 1 {
					t.Errorf("%d events %s, want 1", n, kind)
				}
			}
		})
	}
}

// latePlan stands before the provider and holds every status of the plan for two seconds.
func latePlan(t *testing.T, provider string) string {
	t.Helper()
	target, err := url.Parse(provider)
	if err != nil {
		t.Fatal(err)
	}
	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.ModifyResponse = func(r *http.Response) error {
		if r.Request.Method == http.MethodGet && r.Request.URL.Path == "/admin/plan" {
			time.Sleep(2 * time.Second)
		}
		return nil
	}
	server := httptest.NewServer(proxy)
	t.Cleanup(server.Close)
	return server.URL
}

func TestScenario_FaultsOfTheAI(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		calls  int // that would have been paid for
		events map[string]int
	}{
		"ai_error":   {2, map[string]int{"fault_started": 1, "ai_failed": 1, "retried": 1}},
		"ai_silence": {3, map[string]int{"fault_started": 1, "ai_failed": 1, "retried": 1}},
		"ai_broken":  {3, map[string]int{"fault_started": 1, "ai_failed": 0, "retried": 0}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newScenarioStack(t, stackOptions{})
			s.grafana.hangs.Store(true) // nothing of it may reach the run
			s.startRunner()
			v := s.visitor()
			id := newKey()
			s.at(v).post("/runs", "", fields{"id": id, "preset": name}, http.StatusOK)
			got := s.ended(v, id, 3*time.Minute)
			if got.Status != "finished" || got.Result != "kept" || got.Promises[1].Checked != tt.calls || got.has("run_ended") != 1 {
				t.Errorf("%s", toJSON(t, got))
			}
			for kind, want := range tt.events {
				if n := got.has(kind); n != want {
					t.Errorf("%d events %s, want %d", n, kind, want)
				}
			}
			if n := len(s.provider.requests()); n != 0 || s.visitorStatus(*got.CampaignID) != "ready" {
				t.Errorf("%d requests to the provider", n)
			}
			// The campaign of the last run does not block the next one.
			if meta := s.at(v).get("/meta", http.StatusOK); strings.Contains(meta, "blocker") {
				t.Error(meta)
			}
		})
	}
}

// Nobody serves the texts, so the moment never comes. The run goes on without the death and says why.
func TestScenario_MissedMomentIsUntested(t *testing.T) {
	t.Parallel()
	s := newScenarioStack(t, stackOptions{})
	s.shrink()
	s.startRunner()
	v := s.visitor()
	s.pause(domain.SMS)
	death := faultOf("worker_death", domain.SMS, 0, 30)
	death["moment"], death["count"] = "requested", 1
	id := s.begin(v, death)
	testkit.Eventually(t, 2*time.Minute, "the runner to give up", func() bool {
		raw, err := os.ReadFile(filepath.Join(s.settings.Dir, id+".jsonl"))
		return err == nil && strings.Contains(string(raw), `"missed":"moment_missed"`)
	})
	s.stack.begin()
	got := s.ended(v, id, 2*time.Minute)
	for _, p := range got.Promises {
		want := ""
		if p.Fault != "" {
			want = "moment_missed"
		}
		if p.Reason != want || (p.Result == "untested") != (want != "") {
			t.Errorf("%s", toJSON(t, p))
		}
	}
	if len(got.Promises) != 8 || got.Result != "untested" || len(s.gate.requests()) != 1 {
		t.Errorf("%s, the gate was asked %v", got.Result, s.gate.requests())
	}
}

func TestScenario_RefusesDeathsWithoutDocker(t *testing.T) {
	t.Parallel()
	s := newScenarioStack(t, stackOptions{noWorker: true})
	s.gate.isBlind = true
	s.startRunner()
	runner := s.at(s.visitor())
	body := fields{"id": newKey(), "faults": []fields{{"id": "a", "kind": "valkey_death", "at": 0, "seconds": 30}}}
	if got := runner.post("/runs", "", body, http.StatusConflict); !strings.Contains(got, "docker_unavailable") {
		t.Error(got)
	}
	if meta := runner.get("/meta", http.StatusOK); !strings.Contains(meta, `"is_docker_available":false`) {
		t.Error(meta)
	}
}

// The runner dies while it kills a service, before or after the gate did it. The next one looks at the time
// of the last death and kills nobody twice.
func TestScenario_KilledRunnerKillsOnce(t *testing.T) {
	t.Parallel()
	for name, isLate := range map[string]bool{"before the kill": false, "after the kill": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newScenarioStack(t, stackOptions{})
			s.shrink()
			v := s.visitor()
			deaths := &killer{isLate: isLate}
			s.settings.Gate = deaths.before(t, s.settings.Gate)
			dead := make(chan struct{}, 10)
			process := startSelf(t, "runner", runnerEnv+"="+toJSON(t, s.settings))
			deaths.kill = func() { kill(process); dead <- struct{}{} }
			s.waitForRunner()
			id := s.begin(v, fields{"id": "v", "kind": "valkey_death", "at": 0, "seconds": 30})
			for range 2 { // at the kill, and at the opening of all services in the end
				select {
				case <-dead:
				case <-time.After(3 * time.Minute):
					t.Fatal("the runner did not get there")
				}
				deaths.mu.Lock()
				process = startSelf(t, "runner", runnerEnv+"="+toJSON(t, s.settings))
				deaths.mu.Unlock()
				s.waitForRunner()
			}
			got := s.ended(v, id, 3*time.Minute)
			got.keptAll(t)
			kills := slices.DeleteFunc(s.gate.requests(), func(path string) bool { return path != "/kill" })
			if len(kills) != 1 || got.has("service_died") != 1 || got.has("service_ready") != 1 {
				t.Errorf("%d kills: %s", len(kills), toJSON(t, got.Events))
			}
			// Three runners drew it, and the first answer of Grafana was lost.
			testkit.Eventually(t, testWait, "the mark of the death", func() bool {
				m, isDrawn := s.grafana.drawn(t)["Valkey ölümü"]
				return isDrawn && m.TimeEnd-m.Time >= 1000 && slices.Contains(m.Tags, "campaign:"+*got.CampaignID)
			})
			if n := len(s.grafana.drawn(t)); n != 1 {
				t.Errorf("%d marks", n)
			}
		})
	}
}

func TestScenario_RefusesImpossibleFaults(t *testing.T) {
	t.Parallel()
	s := newScenarioStack(t, stackOptions{noWorker: true})
	s.startRunner()
	runner := s.at(s.visitor())
	for name, tt := range map[string]struct {
		body   fields
		status int
		code   string
	}{
		"combination": {fields{"faults": []fields{faultOf("unreachable", "", 0, 30), faultOf("unavailable", domain.SMS, 0, 30)}},
			http.StatusUnprocessableEntity, "unreachable_with_answer"},
		"duration":       {fields{"faults": []fields{faultOf("unavailable", domain.SMS, 0, 7)}}, http.StatusUnprocessableEntity, "duration_not_allowed"},
		"unknown preset": {fields{"preset": "x"}, http.StatusBadRequest, "invalid_request"},
		"preset and more": {fields{"preset": "refused_text", "faults": []fields{faultOf("spam", domain.Email, 0, 0)}},
			http.StatusBadRequest, "invalid_request"},
	} {
		tt.body["id"] = newKey()
		if body := runner.post("/runs", "", tt.body, tt.status); !strings.Contains(body, tt.code) {
			t.Errorf("%s: %s", name, body)
		}
	}
	if list := runner.get("/runs", http.StatusOK); list != "[]" {
		t.Errorf("a refused run is stored: %s", list)
	}
}

func (s *scenarioStack) plan() string {
	s.Helper()
	answer := httptest.NewRecorder()
	s.provider.handler().ServeHTTP(answer, httptest.NewRequest(http.MethodGet, "/admin/plan", nil))
	return answer.Body.String()
}

// killer forwards to a service, except that the first request of each step kills the runner: either before
// the service hears of it, or after the service answered.
type killer struct {
	mu     sync.Mutex
	kill   func()
	isLate bool
	killed []string
}

func (k *killer) before(t testing.TB, target string) string {
	address, err := url.Parse(target)
	if err != nil {
		t.Fatal(err)
	}
	proxy := httputil.NewSingleHostReverseProxy(address)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		step := r.Method + " " + filepath.Base(r.URL.Path)
		k.mu.Lock()
		defer k.mu.Unlock()
		if r.Method == http.MethodGet || slices.Contains(k.killed, step) {
			proxy.ServeHTTP(w, r)
			return
		}
		k.killed = append(k.killed, step)
		if k.isLate {
			proxy.ServeHTTP(httptest.NewRecorder(), r)
		}
		k.kill()
		panic(http.ErrAbortHandler)
	}))
	t.Cleanup(server.Close)
	return server.URL
}

// The runner dies at each of its own steps, before and after the step took effect. The next one finishes
// the same run and does no step twice.
func TestScenario_KilledRunnerFinishesTheRun(t *testing.T) {
	t.Parallel()
	for name, isLate := range map[string]bool{"before the effect": false, "after the effect": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newScenarioStack(t, stackOptions{})
			s.shrink()
			v := s.visitor()
			deaths := &killer{isLate: isLate}
			s.settings.API, s.settings.Provider = deaths.before(t, s.settings.API), deaths.before(t, s.settings.Provider)
			dead := make(chan struct{}, 10)
			process := startSelf(t, "runner", runnerEnv+"="+toJSON(t, s.settings))
			deaths.kill = func() { kill(process); dead <- struct{}{} }
			done := make(chan struct{})
			t.Cleanup(func() { close(done) })
			go func() { // Docker starts it again
				for {
					select {
					case <-done:
						return
					case <-dead:
						deaths.mu.Lock()
						process = startSelf(t, "runner", runnerEnv+"="+toJSON(t, s.settings))
						deaths.mu.Unlock()
					}
				}
			}()
			s.waitForRunner()
			id := newKey()
			// The screen repeats a request that got no answer.
			testkit.Eventually(t, 2*testWait, "the run to end", func() bool {
				r := s.at(v).send(http.MethodPost, "/runs", "", fields{"id": id})
				return r.err == nil && r.status == http.StatusOK && parseRun(t, r.body).Status != "running"
			})
			got := s.run(v, id)
			if got.Status != "finished" || got.Reason != "" {
				t.Fatalf("%s", toJSON(t, got))
			}
			got.keptAll(t)
			// Whether the AI was already asked when the runner died is a matter of time.
			deaths.killed = slices.DeleteFunc(deaths.killed, func(step string) bool { return step == "POST retry" })
			if want := []string{"POST campaigns", "PUT plan", "POST launch", "DELETE plan"}; !slices.Equal(deaths.killed, want) {
				t.Errorf("died at %v, want %v", deaths.killed, want)
			}
			if n := testkit.Query[int](t, s.db, "SELECT count(*) FROM campaigns"); n != 1 {
				t.Errorf("%d campaigns", n)
			}

			// The cancelling of a stopped run.
			s.pause(domain.SMS, domain.Email)
			id = s.begin(v)
			testkit.Eventually(t, testWait, "the launch", func() bool { return s.run(v, id).has("launched") == 1 })
			s.at(v).post("/runs/"+id+"/stop", "", fields{}, http.StatusOK)
			testkit.Eventually(t, 2*testWait, "the stopped run to end", func() bool {
				r := s.at(v).send(http.MethodGet, "/runs/"+id, "", fields{})
				return r.err == nil && r.status == http.StatusOK && parseRun(t, r.body).Status == "stopped"
			})
			if !slices.Contains(deaths.killed, "POST cancel") {
				t.Errorf("died at %v", deaths.killed)
			}
			if n := testkit.Query[int](t, s.db, "SELECT count(*) FROM campaign_channels WHERE cancel_reason = 'user'"); n != 2 {
				t.Errorf("%d channels cancelled", n)
			}
		})
	}
}

func TestScenario_StreamSurvivesTheServices(t *testing.T) {
	t.Parallel()
	s := newScenarioStack(t, stackOptions{})
	db, api := testkit.NewProxy(t, s.addrOf(s.settings.DB)), testkit.NewProxy(t, s.addr)
	db.Open(t)
	api.Open(t)
	address, err := url.Parse(s.settings.DB)
	if err != nil {
		t.Fatal(err)
	}
	address.Host = db.Addr
	s.settings.DB, s.settings.API = address.String(), "http://"+api.Addr
	s.startRunner()
	v := s.visitor()
	id := s.begin(v)
	testkit.Eventually(t, testWait, "the first numbers", func() bool { return s.run(v, id).Numbers != nil })

	first := s.listen(v, id)
	if got := first(); got.ID != id || len(got.Events) == 0 {
		t.Fatalf("the stream starts with %s", toJSON(t, got))
	}
	db.Close()
	api.Close()
	for range 5 { // changes go on arriving: the gate is still read
		if got := first(); got.Status != "running" {
			t.Fatalf("%s", toJSON(t, got))
		}
	}
	if got := s.listen(v, id)(); got.ID != id || got.Numbers == nil || got.has("launched") != 1 {
		t.Errorf("a new connection starts with %s", toJSON(t, got))
	}
	db.Open(t)
	api.Open(t)
	s.at(v).post("/runs/"+id+"/stop", "", fields{}, http.StatusOK)
	s.ended(v, id, testWait)
}

func (s *scenarioStack) addrOf(raw string) string {
	s.Helper()
	address, err := url.Parse(raw)
	if err != nil {
		s.Fatal(err)
	}
	return address.Host
}

// listen opens a live stream. Every call of next waits for the next state.
func (s *scenarioStack) listen(v *visitor, id string) (next func() runState) {
	s.Helper()
	ctx, cancel := context.WithTimeout(s.Context(), testWait)
	s.Cleanup(cancel)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, s.at(v).base+"/runs/"+id+"/events", nil)
	if err != nil {
		s.Fatal(err)
	}
	response, err := (&http.Client{Jar: v.client.Jar}).Do(request)
	if err != nil {
		s.Fatal(err)
	}
	s.Cleanup(func() { _ = response.Body.Close() })
	lines := bufio.NewScanner(response.Body)
	lines.Buffer(nil, 1<<20)
	return func() runState {
		s.Helper()
		isState := false
		for lines.Scan() {
			if name, ok := strings.CutPrefix(lines.Text(), "event: "); ok {
				isState = name == "state"
			}
			if data, ok := strings.CutPrefix(lines.Text(), "data: "); ok && isState {
				return parseRun(s, data)
			}
		}
		s.Fatalf("the stream ended: %v", lines.Err())
		return runState{}
	}
}

type seriesState struct {
	runState
	Total int
	Runs  []runState
}

func (s *scenarioStack) series(v *visitor, id string) seriesState {
	s.Helper()
	var now seriesState
	body := s.at(v).get("/runs/"+id, http.StatusOK)
	if err := json.Unmarshal([]byte(body), &now, json.MatchCaseInsensitiveNames(true)); err != nil {
		s.Fatalf("%v: %s", err, body)
	}
	return now
}

// Without Docker the short presets still play. The runner dies in the second one.
func TestScenario_AllPresetsInOneSeries(t *testing.T) {
	t.Parallel()
	s := newScenarioStack(t, stackOptions{})
	s.shrink()
	s.gate.isBlind = true
	stop := s.startRunner()
	v := s.visitor()
	busy := s.addCampaign(people{domain.SMS: 5})

	id := newKey()
	s.at(v).post("/runs", "", fields{"id": id, "preset": "all"}, http.StatusOK)
	testkit.Eventually(t, testWait, "the series to wait for the other campaign", func() bool {
		return s.series(v, id).WaitingFor == "campaign_active"
	})
	testkit.Exec(t, s.db, "UPDATE campaign_channels SET status = 'completed', finished_at = now() WHERE campaign_id = $1", busy)
	testkit.Exec(t, s.db, "UPDATE campaigns SET status = 'completed', finished_at = now() WHERE id = $1", busy)
	if body := s.at(v).post("/runs", "", fields{"id": newKey(), "preset": "all"}, http.StatusConflict); !strings.Contains(body, "run_active") {
		t.Error(body)
	}
	at := func(preset int) func() bool { // counts from one
		return func() bool { return len(s.series(v, id).Runs) == preset }
	}
	testkit.Eventually(t, 2*time.Minute, "the second preset", at(2))
	stop()
	s.startRunner()
	testkit.Eventually(t, 4*time.Minute, "the run after the one that needs Docker", at(8))
	s.at(v).post("/runs/"+id+"/stop", "", fields{}, http.StatusOK)
	testkit.Eventually(t, testWait, "the series to end", func() bool { return s.series(v, id).Status != "running" })

	got := s.series(v, id)
	if got.Status != "stopped" || got.Result != "untested" || got.Total != 25 || len(got.Runs) != 8 {
		t.Errorf("the series is %s %s with %d of %d runs", got.Status, got.Result, len(got.Runs), got.Total)
	}
	want := []string{"kept", "kept", "kept", "kept", "untested", "untested", "untested", ""}
	// So few people have their messages before the campaign is refused or a consent closes, unless the computer is slow.
	for _, i := range []int{4, 5} {
		if got.Runs[i].Result == "kept" {
			want[i] = "kept"
		}
	}
	for i, r := range got.Runs {
		if r.Result != want[i] || i < 7 && r.Status != "finished" {
			t.Errorf("run %d: %s", i+1, toJSON(t, s.run(v, r.ID)))
		}
	}
	if got.Runs[6].Reason != "docker_unavailable" || got.Runs[7].Status != "stopped" {
		t.Errorf("%s", toJSON(t, got.Runs[6:]))
	}
	s.at(v).post("/runs/"+id+"/stop", "", fields{}, http.StatusConflict)
	var list []seriesState
	if err := json.Unmarshal([]byte(s.at(v).get("/runs", http.StatusOK)), &list, json.MatchCaseInsensitiveNames(true)); err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || len(list[0].Runs) != 8 {
		t.Errorf("the history shows %s", toJSON(t, list))
	}
	if meta := s.at(v).get("/meta", http.StatusOK); strings.Contains(meta, "run_active") {
		t.Error("the series still blocks the next run")
	}
}
