package test

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/cookiejar"
	"os"
	"os/exec"
	"sync"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"go.opentelemetry.io/otel"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"smart-campaign-composer/internal/application/campaign"
	"smart-campaign-composer/internal/application/composer"
	"smart-campaign-composer/internal/application/delivery"
	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/infrastructure/bootstrap"
	"smart-campaign-composer/internal/infrastructure/llm"
	"smart-campaign-composer/internal/infrastructure/postgres"
	"smart-campaign-composer/internal/infrastructure/provider"
	"smart-campaign-composer/internal/infrastructure/river"
	"smart-campaign-composer/internal/infrastructure/telemetry"
	"smart-campaign-composer/internal/infrastructure/valkey"
	"smart-campaign-composer/internal/obs"
	"smart-campaign-composer/internal/presentation/httpapi"
	"smart-campaign-composer/internal/presentation/worker"
	"smart-campaign-composer/internal/test/testkit"
)

// The test program starts itself again as a second process when a test has to kill one.
const (
	roleEnv   = "SCC_TEST_ROLE"
	dbEnv     = "SCC_TEST_DB"
	valkeyEnv = "SCC_TEST_VALKEY"
	aiEnv     = "SCC_TEST_AI"
	addrEnv   = "SCC_TEST_ADDR"
	sendEnv   = "SCC_TEST_PROVIDER"
	otlpEnv   = "SCC_TEST_OTLP"    // exports telemetry like the real process
	innerEnv  = "SCC_TEST_METRICS" // address of /metrics
	toggleEnv = "SCC_TEST_TOGGLES"
)

// metrics holds what all tests of this process counted.
var metrics = sdkmetric.NewManualReader()

func TestMain(m *testing.M) {
	switch os.Getenv(roleEnv) {
	case "":
		otel.SetMeterProvider(sdkmetric.NewMeterProvider(sdkmetric.WithReader(metrics)))
		os.Exit(m.Run())
	case "worker":
		must(runWorker(context.Background(), workerSetup{
			db: os.Getenv(dbEnv), provider: os.Getenv(sendEnv),
			stackOptions: stackOptions{cache: os.Getenv(valkeyEnv), ai: remoteAI{os.Getenv(aiEnv)}, log: observedLog("worker"), isToggling: os.Getenv(toggleEnv) != ""},
		}))
	case "runner":
		var settings runnerSettings
		must(json.Unmarshal([]byte(os.Getenv(runnerEnv)), &settings))
		must(runRunner(context.Background(), settings, zap.NewNop()))
	case "api":
		log := observedLog("api")
		app, _, err := newAPI(context.Background(), os.Getenv(dbEnv), os.Getenv(valkeyEnv), stackOptions{log: log, isLive: true})
		must(err)
		if os.Getenv(otlpEnv) != "" {
			store, _, err := openStore(context.Background(), os.Getenv(dbEnv))
			must(err)
			go func() { _ = delivery.NewMonitor(store, log).MonitorBacklog(context.Background()) }()
		}
		must(httpapi.Listen(app, os.Getenv(addrEnv))(context.Background()))
	}
}

// observedLog sets this process up like the real one when the test collects its telemetry.
func observedLog(service string) *zap.Logger {
	endpoint := os.Getenv(otlpEnv)
	if endpoint == "" {
		return zap.NewNop()
	}
	all, err := telemetry.Setup(context.Background(), service, endpoint, os.Stdout)
	must(err)
	obs.Announce(context.Background())
	_, err = bootstrap.StartInternal(context.Background(), os.Getenv(innerEnv), all.Metrics, nil)
	must(err)
	return all.Log
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func openStore(ctx context.Context, url string) (*postgres.DB, func(), error) {
	pool, err := postgres.Open(ctx, url)
	if err != nil {
		return nil, nil, err
	}
	jobs, err := river.NewJobs(pool)
	return postgres.New(pool, jobs), pool.Close, err
}

var testPolicy = domain.ContentPolicy{AllowedDomains: []string{"magaza.example"}}

func newAPI(ctx context.Context, url, cache string, o stackOptions) (*fiber.App, func(), error) {
	log := o.log
	const manyRequests = 1000 // tests create campaigns faster than people
	store, closeStore, err := openStore(ctx, url)
	if err != nil {
		return nil, nil, err
	}
	client, err := valkey.Open(cache, log)
	if err != nil {
		return nil, nil, err
	}
	stop := func() { client.Close(); closeStore() }
	return httpapi.New(httpapi.Options{
		Log: log, IsLiveMode: o.isLive,
		OwnerLimit: cmp.Or(o.ownerLimit, manyRequests), IPLimit: cmp.Or(o.ipLimit, manyRequests),
		Composer:  composer.New(store, log, !o.isLive),
		Reader:    campaign.NewReader(store),
		Campaigns: campaign.New(store, testPolicy, log),
		Live:      campaign.NewLive(store, log, campaign.LiveTimings{Every: 100 * time.Millisecond, GiveUp: 2 * time.Second}),
		Feed:      composer.NewFeed(valkey.NewDrafts(client), log),
		Canceller: delivery.NewCanceller(store, log),
		Inbox:     delivery.NewInbox(store, log), WebhookSecret: testWebhookSecret,
		Policy:    testPolicy,
		ButtonURL: testButtonURL,
	}), stop, nil
}

// testRetryWaits are far longer than the real ones, so that no retry comes before a test moves its time.
var testRetryWaits = []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute}

type workerSetup struct {
	db, provider string
	stackOptions
}

func runWorker(ctx context.Context, w workerSetup) error {
	log := w.log
	if !w.isToggling {
		w.without = append([]string{river.ToggleArgs{}.Kind()}, w.without...)
	}
	pool, err := postgres.Open(ctx, w.db)
	if err != nil {
		return err
	}
	defer pool.Close()
	jobs, err := river.NewJobs(pool)
	if err != nil {
		return err
	}
	client, err := valkey.Open(w.cache, log)
	if err != nil {
		return err
	}
	defer client.Close()
	store := postgres.New(pool, jobs)
	messages, waits := provider.NewClient(w.provider, testProviderKey), testRetryWaits
	if w.retryWaits != nil {
		waits = w.retryWaits
	}
	results := delivery.NewResults(store, messages, provider.Codes{}, waits, log)
	sender := delivery.NewSender(store, messages, valkey.NewReceipts(client), results, testButtonURL, log)
	defer sender.Wait()
	runner, err := river.NewClient(pool, log, river.ClientOptions{
		Workers: worker.New(worker.Options{
			Cleanup:   delivery.NewCleanup(store),
			Generator: composer.NewGenerator(store, valkey.NewDrafts(client), w.ai, testBudget, log),
			Preparer:  delivery.NewPreparer(store, log),
			Sender:    sender,
			Results:   results,
			Canceller: delivery.NewCanceller(store, log),
			Toggler:   delivery.NewToggler(store),
		}),
		Periodic:     worker.Periodic(w.without...),
		PollInterval: 100 * time.Millisecond,
	})
	if err != nil {
		return err
	}
	return river.Run(ctx, runner, 10*time.Second)
}

// scriptedAI answers with a function and remembers the calls.
type scriptedAI struct {
	mu     sync.Mutex
	calls  []composer.Call
	answer func(ctx context.Context, n int, call composer.Call) (string, error)
}

func (*scriptedAI) MostUSD(composer.Call) float64 { return 0.01 }

func (a *scriptedAI) Write(ctx context.Context, call composer.Call, onText func(string)) (composer.Answer, error) {
	a.mu.Lock()
	a.calls = append(a.calls, call)
	n := len(a.calls)
	a.mu.Unlock()
	if a.answer == nil {
		return llm.Mock{}.Write(ctx, call, onText)
	}
	text, err := a.answer(ctx, n, call)
	if err == nil {
		onText(text)
	}
	return composer.Answer{Text: text, Usage: composer.Usage{Model: "scripted", InputTokens: 10, OutputTokens: 5, CostUSD: 0.001}}, err
}

func (a *scriptedAI) kinds() []domain.GenerationKind {
	a.mu.Lock()
	defer a.mu.Unlock()
	var kinds []domain.GenerationKind
	for _, c := range a.calls {
		kinds = append(kinds, c.Kind)
	}
	return kinds
}

func answers(texts ...string) func(context.Context, int, composer.Call) (string, error) {
	return func(_ context.Context, n int, _ composer.Call) (string, error) {
		return texts[min(n, len(texts))-1], nil
	}
}

func toJSON(t testing.TB, v any) string {
	t.Helper()
	raw, err := json.Marshal(v, json.Deterministic(true))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

type stackOptions struct {
	template          testkit.Template
	ai                composer.LLM
	log               *zap.Logger
	isLive            bool
	noWorker          bool
	cache             string          // the shared Valkey unless set
	isToggling        bool            // the consent toggler, off because tests count exactly
	without           []string        // periodic jobs that stay off
	messagesPerPerson int             // accepted by the provider, one unless set
	retryWaits        []time.Duration // as long as the real ones unless set
	// AI requests per minute, unlimited unless set.
	ownerLimit, ipLimit int
}

// stack is api and worker in this process over real Postgres and Valkey.
type stack struct {
	testing.TB
	db      testkit.DB
	addr    string
	options stackOptions
	log     *zap.Logger
	// provider is the real mock provider. It accepts everything unless a test gives it a scenario.
	provider *testProvider
	logged   *lockedBuffer // what api and worker of this process log, unless the test brings its own logger
}

const (
	testWait   = 60 * time.Second
	testBudget = 5.0 // dollars a day

	testProviderKey   = "test-key"
	testWebhookSecret = "test-secret"
	testButtonURL     = "https://magaza.example/sepet"
)

// memoryLog keeps the log lines so a test can read them.
func memoryLog() (*zap.Logger, *lockedBuffer) {
	kept := &lockedBuffer{}
	return zap.New(zapcore.NewCore(zapcore.NewJSONEncoder(zap.NewDevelopmentEncoderConfig()), kept, zapcore.DebugLevel)), kept
}

func newStack(t testing.TB, o stackOptions) *stack {
	t.Helper()
	log, logged := memoryLog()
	if o.log == nil {
		o.log = log
	}
	if o.ai == nil {
		o.ai = llm.Mock{}
	}
	if o.cache == "" {
		o.cache = testkit.ValkeyAddr(t)
	}
	db := testkit.NewDB(t, o.template)
	addr := startAPI(t, db.URL, o)
	s := &stack{TB: t, db: db, addr: addr, options: o, log: o.log, logged: logged,
		provider: startProvider(t, "http://"+addr+"/webhooks")}
	t.Cleanup(s.checkSending)
	t.Cleanup(s.explainFailure)
	if !o.noWorker {
		s.work()
	}
	return s
}

// explainFailure shows what the worker did last, because a test that waits for it only knows that it waited.
func (s *stack) explainFailure() {
	if !s.Failed() {
		return
	}
	jobs := testkit.Query[string](s, s.db, `SELECT coalesce(string_agg(concat_ws(' ', id, kind, state, 'attempt', attempt,
			'scheduled', scheduled_at, 'attempted', attempted_at, 'ended', finalized_at, errors::text), E'\n' ORDER BY id), 'none')
		FROM (SELECT * FROM river.river_job ORDER BY id DESC LIMIT 12) latest`)
	s.Logf("latest jobs:\n%s\nlog:\n%s", jobs, s.logged.String())
}

// startAPI serves in this process until the end of the test.
func startAPI(t testing.TB, db string, o stackOptions) (addr string) {
	t.Helper()
	app, closeStore, err := newAPI(t.Context(), db, o.cache, o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeStore)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = app.Listener(listener, fiber.ListenConfig{DisableStartupMessage: true}) }()
	t.Cleanup(func() { _ = app.ShutdownWithTimeout(time.Second) })
	return listener.Addr().String()
}

// work runs a worker in this process until stop or the end of the test.
func (s *stack) work() (stop func()) { return s.workOn(s.db.URL) }

func (s *stack) workOn(db string) (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- runWorker(ctx, workerSetup{db: db, provider: s.provider.URL, stackOptions: s.options})
	}()
	stop = sync.OnceFunc(func() {
		cancel()
		if err := <-done; err != nil {
			s.Error(err)
		}
	})
	s.Cleanup(stop)
	return stop
}

// visitor is one browser: it keeps its cookie.
type visitor struct {
	testing.TB
	base   string
	client *http.Client
	header http.Header // sent with every request
}

func newVisitor(t testing.TB, addr string) *visitor {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	v := &visitor{TB: t, base: "http://" + addr + "/api", client: &http.Client{Jar: jar, Timeout: 20 * time.Second}}
	v.get("/meta", http.StatusOK)
	return v
}

func (s *stack) visitor() *visitor { return newVisitor(s.TB, s.addr) }

type reply struct {
	status int
	body   string
	err    error
	header http.Header
}

func (v *visitor) send(method, path, key string, body any) reply {
	raw, err := json.Marshal(body)
	if err != nil {
		return reply{err: err}
	}
	request, err := http.NewRequest(method, v.base+path, bytes.NewReader(raw))
	if err != nil {
		return reply{err: err}
	}
	maps.Copy(request.Header, v.header)
	if key != "" {
		request.Header.Set("Idempotency-Key", key)
	}
	response, err := v.client.Do(request)
	if err != nil {
		return reply{err: err}
	}
	defer func() { _ = response.Body.Close() }()
	content, err := io.ReadAll(response.Body)
	return reply{status: response.StatusCode, body: string(content), err: err, header: response.Header}
}

func (v *visitor) expect(r reply, status int) string {
	v.Helper()
	if r.err != nil || r.status != status {
		v.Fatalf("got %d %s %v, want %d", r.status, r.body, r.err, status)
	}
	return r.body
}

func (v *visitor) get(path string, status int) string {
	v.Helper()
	return v.expect(v.send(http.MethodGet, path, "", struct{}{}), status)
}

func (v *visitor) post(path, key string, body any, status int) string {
	v.Helper()
	return v.expect(v.send(http.MethodPost, path, key, body), status)
}

// state is the part of the response that tests look at.
type state struct {
	ID         string  `json:"id"`
	Status     string  `json:"status"`
	Version    int64   `json:"version"`
	Reason     *string `json:"rejection_reason"`
	Failure    *struct{ Stage, Code string }
	Generation struct {
		ID, Kind, Status string
		Run              int
		Restarted        bool
		Error            *string
	}
	Audience *struct {
		Description  string
		Everyone     bool
		Unique       int64 `json:"unique_recipients"`
		Unsupported  []string
		Acknowledged bool `json:"unsupported_acknowledged"`
	}
	Channels []struct {
		Channel    domain.Channel
		Enabled    bool
		Recipients int64
		Content    map[string]any
		Delivery   *progress
	}
}

type progress struct {
	Status  string
	Target  int64
	Counts  map[string]int64
	Reasons []struct {
		Status, Reason string
		Count          int64
	}
	Wait *struct {
		Reason string
		Until  time.Time
	}
	NextRetryAt  *time.Time `json:"next_retry_at"`
	CancelReason *string    `json:"cancel_reason"`
}

func (s state) isIdle() bool {
	return s.Generation.Status == "succeeded" || s.Generation.Status == "failed"
}

func (s state) recipients(channel domain.Channel) int64 {
	for _, c := range s.Channels {
		if c.Channel == channel {
			return c.Recipients
		}
	}
	return 0
}

func (s state) delivery(channel domain.Channel) progress {
	for _, c := range s.Channels {
		if c.Channel == channel && c.Delivery != nil {
			return *c.Delivery
		}
	}
	return progress{}
}

func parse(t testing.TB, body string) state {
	t.Helper()
	var s state
	if err := json.Unmarshal([]byte(body), &s, json.MatchCaseInsensitiveNames(true)); err != nil {
		t.Fatalf("%v: %s", err, body)
	}
	return s
}

func prompt(text string) map[string]string { return map[string]string{"prompt": text} }

func newKey() string { return domain.NewGenerationID().String() }

func (v *visitor) campaign(id string) state {
	v.Helper()
	return parse(v, v.get("/campaigns/"+id, http.StatusOK))
}

// settled waits until no AI generation runs.
func (v *visitor) settled(id string) state {
	v.Helper()
	var s state
	testkit.Eventually(v, 60*time.Second, "the ai work to finish", func() bool {
		s = v.campaign(id)
		return s.isIdle()
	})
	return s
}

func (v *visitor) create(text string) state {
	v.Helper()
	id := newKey()
	v.post("/campaigns", id, prompt(text), http.StatusOK)
	return v.settled(id)
}

// remoteAI asks the test that started this process.
type remoteAI struct{ url string }

func (remoteAI) MostUSD(composer.Call) float64 { return 0.01 }

func (a remoteAI) Write(ctx context.Context, call composer.Call, onText func(string)) (composer.Answer, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, a.url+"/"+string(call.Kind), nil)
	if err != nil {
		return composer.Answer{}, err
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return composer.Answer{}, err
	}
	defer func() { _ = response.Body.Close() }()
	if code := response.Header.Get("Refusal"); code != "" {
		return composer.Answer{}, &composer.LLMError{Code: domain.GenerationError(code), IsTemporary: true}
	}
	if response.Header.Get("Is-Answer") != "" {
		text, err := io.ReadAll(response.Body)
		onText(string(text))
		return composer.Answer{Text: string(text), Finish: "stop", Usage: composer.Usage{Model: "remote", InputTokens: 10, OutputTokens: 5, CostUSD: 0.001}}, err
	}
	piece := make([]byte, 1024)
	for {
		n, err := response.Body.Read(piece)
		if n > 0 {
			onText(string(piece[:n]))
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return composer.Answer{}, err
		}
	}
	if response.StatusCode != http.StatusOK {
		return composer.Answer{}, errors.New("the test gave no answer")
	}
	return llm.Mock{}.Write(ctx, call, func(string) {})
}

// startSelf runs this test program as another process.
func startSelf(t testing.TB, role string, env ...string) *exec.Cmd {
	t.Helper()
	return startSelfInto(t, t.Output(), role, env...)
}

func startSelfInto(t testing.TB, output io.Writer, role string, env ...string) *exec.Cmd {
	t.Helper()
	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	process := exec.Command(program)
	process.Env = append(append(os.Environ(), roleEnv+"="+role), env...)
	process.Stdout, process.Stderr = output, output
	if err := process.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { kill(process) })
	return process
}

// kill ends a process that startSelf started, without any chance to clean up.
func kill(process *exec.Cmd) {
	_ = process.Process.Kill()
	_ = process.Wait()
}
