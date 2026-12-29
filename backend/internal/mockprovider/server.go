// Package mockprovider is an SMS and email provider modelled on Twilio. It shares no code with the
// application, as a real outside service would not.
package mockprovider

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json/v2"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"uuid"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.uber.org/zap"

	"smart-campaign-composer/internal/infrastructure/config"
)

// Server accepts sends and reports their results later.
type Server struct {
	cfg       config.MockProvider
	log       *zap.Logger
	public    http.Handler
	admin     http.Handler
	client    *http.Client
	channels  map[string]*channel
	startedAt time.Time
	// background ends the waiting webhooks.
	background context.Context //nolint:containedctx // belongs to the process, not to a request
	stop       context.CancelFunc
	reports    sync.WaitGroup

	// bootID changes with every start. Whoever saw another one knows that the records are lost.
	bootID          string
	hashKey         string
	waitingWebhooks atomic.Int64
	plan            atomic.Pointer[plan] // the last one, also after its end
	changePlan      sync.Mutex
}

func New(cfg config.MockProvider, log *zap.Logger) *Server {
	s := &Server{
		cfg: cfg, log: log, startedAt: time.Now().Truncate(time.Millisecond),
		client: &http.Client{Timeout: 10 * time.Second}, bootID: uuid.New().String(), hashKey: rand.Text(),
		channels: map[string]*channel{
			"sms": newChannel("sms", cfg.RandomSeed), "email": newChannel("email", cfg.RandomSeed),
		},
	}
	s.background, s.stop = context.WithCancel(context.Background())
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/{channel}/messages", s.guard(s.send))
	mux.HandleFunc("GET /v1/{channel}/messages", s.guard(s.query))
	s.public = otelhttp.NewHandler(mux, "mock-provider")
	s.admin = s.adminHandler()
	return s
}

// ServeHTTP serves both parts at one address, for tests. The process gives each its own port.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/admin/") {
		s.admin.ServeHTTP(w, r)
		return
	}
	s.public.ServeHTTP(w, r)
}

// Close drops the webhooks still waiting, as a crash would.
func (s *Server) Close() {
	s.stop()
	s.reports.Wait()
}

// Run serves the public part until ctx ends. While a plan makes the provider unreachable nobody listens,
// so the computer itself refuses the connections.
func (s *Server) Run(ctx context.Context) error {
	defer s.Close()
	server := &http.Server{Handler: s.public, ReadHeaderTimeout: 5 * time.Second}
	defer context.AfterFunc(ctx, func() { _ = server.Close() })()
	for {
		listener, err := listen(ctx, s.cfg.HTTPAddr)
		if err != nil {
			return err
		}
		serving, stopServing := context.WithCancel(ctx)
		var isCut atomic.Bool
		var watch sync.WaitGroup
		watch.Go(func() {
			if s.waitUntilUnreachable(serving, true) {
				isCut.Store(true)
				_ = listener.Close()
			}
		})
		err = server.Serve(listener)
		stopServing()
		watch.Wait()
		if ctx.Err() != nil {
			return nil
		}
		if !isCut.Load() {
			return fmt.Errorf("serving http: %w", err)
		}
		if !s.waitUntilUnreachable(ctx, false) {
			return nil
		}
	}
}

// ServeAdmin serves /admin until ctx ends. The internal network is its only guard: the port is never
// published.
func (s *Server) ServeAdmin(ctx context.Context) error {
	listener, err := listen(ctx, s.cfg.AdminAddr)
	if err != nil {
		return err
	}
	server := &http.Server{Handler: s.admin, ReadHeaderTimeout: 5 * time.Second}
	defer context.AfterFunc(ctx, func() { _ = server.Close() })()
	if err := server.Serve(listener); ctx.Err() == nil {
		return fmt.Errorf("serving admin: %w", err)
	}
	return nil
}

func listen(ctx context.Context, addr string) (net.Listener, error) {
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("listening on %s: %w", addr, err)
	}
	return listener, nil
}

func (s *Server) isUnreachable() bool {
	now := time.Now()
	p := s.currentPlan(now)
	return p != nil && p.isUnreachable(now)
}

// waitUntilUnreachable waits for that state to become want. It reports false when ctx ends first.
func (s *Server) waitUntilUnreachable(ctx context.Context, want bool) bool {
	const every = 20 * time.Millisecond
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for s.isUnreachable() != want {
		select {
		case <-ticker.C:
		case <-ctx.Done():
			return false
		}
	}
	return true
}

type channelHandler func(http.ResponseWriter, *http.Request, *channel)

func (s *Server) guard(next channelHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		want := []byte("Bearer " + s.cfg.ProviderKey.Reveal())
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), want) != 1 {
			refuse(w, http.StatusUnauthorized, 20003, "Authentication Error")
			return
		}
		c, ok := s.channels[r.PathValue("channel")]
		if !ok {
			refuse(w, http.StatusNotFound, 20404, "Unknown channel")
			return
		}
		next(w, r, c)
	}
}

func (s *Server) send(w http.ResponseWriter, r *http.Request, c *channel) {
	const maxBody = 1 << 20
	var request sendRequest
	err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, maxBody), &request, json.RejectUnknownMembers(true))
	if err != nil || len(request.To) == 0 || request.Content == (content{}) {
		refuse(w, http.StatusBadRequest, 20001, "Invalid request")
		return
	}
	now := time.Now()
	if p := s.currentPlan(now); p != nil {
		s.sendPlanned(w, r, c, request, p)
		return
	}
	answer, isScripted, hasScenario := c.take(func(sc *scenario) *[]scenarioResponse { return &sc.Responses })
	if !hasScenario {
		answer = s.randomAnswer(c, now)
	} else if !isScripted {
		answer.Status = http.StatusAccepted
	}
	if answer.Status != http.StatusAccepted {
		respond(w, answer)
		return
	}
	if !c.allow(len(request.To), now) {
		respond(w, scenarioResponse{Status: http.StatusTooManyRequests, RetryAfter: c.retryAfter(now)})
		return
	}
	s.accept(c, request)
	if answer.NoReply {
		s.leaveWaiting(r.Context())
	}
	writeAccepted(w)
}

// accept records the people and reports their results later.
func (s *Server) accept(c *channel, request sendRequest) { s.acceptWith(c, request, false) }

// acceptSilently is for a request that gets no answer: a result would tell the caller what became of it.
func (s *Server) acceptSilently(c *channel, request sendRequest) { s.acceptWith(c, request, true) }

func (s *Server) acceptWith(c *channel, request sendRequest, isSilent bool) {
	now := time.Now()
	p := s.currentPlan(now)
	if p != nil {
		planned, isUnknown := p.fates(c.name, request.To, now)
		messages, fates := c.accept(request, planned, s.cfg.PersonErrors, now)
		delay := s.cfg.WebhookDelay
		if isUnknown {
			delay /= 10 // before the first delivery of the next batch, which would prove that the text is fine
		}
		way := p.travel(c.name, delay, now)
		way.Drop = way.Drop || isSilent
		s.reportLater(c, messages, fates, way)
		return
	}
	messages, fates := c.accept(request, nil, s.cfg.PersonErrors, now)
	s.reportLater(c, messages, fates, c.plan(s.cfg.WebhookFaults, s.cfg.WebhookDelay))
}

// randomAnswer imitates a bad day. 400 and 401 are left to scenarios: they mean a mistake of ours,
// and a random one would cancel a healthy campaign.
func (s *Server) randomAnswer(c *channel, now time.Time) scenarioResponse {
	if c.roll() < s.cfg.RateLimited {
		return scenarioResponse{Status: http.StatusTooManyRequests, RetryAfter: c.retryAfter(now)}
	}
	if c.roll() >= s.cfg.RequestErrors {
		return scenarioResponse{Status: http.StatusAccepted}
	}
	switch kind := c.roll(); {
	case kind < 0.4:
		return scenarioResponse{Status: http.StatusServiceUnavailable}
	case kind < 0.7:
		return scenarioResponse{Status: http.StatusInternalServerError}
	default:
		return scenarioResponse{Status: http.StatusAccepted, NoReply: true}
	}
}

func (s *Server) query(w http.ResponseWriter, r *http.Request, c *channel) {
	answer, isScripted, _ := c.take(func(sc *scenario) *[]scenarioResponse { return &sc.Queries.Responses })
	if isScripted && answer.Status != http.StatusOK {
		respond(w, answer)
		return
	}
	const defaultSize, maxSize = 50, 1000
	batch, err := uuid.Parse(r.FormValue("batch_id"))
	size, sizeErr := number(r.FormValue("page_size"), defaultSize)
	offset, offsetErr := number(r.FormValue("page_token"), 0)
	if err != nil || sizeErr != nil || offsetErr != nil || size == 0 {
		refuse(w, http.StatusBadRequest, 20001, "Invalid query")
		return
	}
	page, isKnown := c.page(batch.String(), offset, min(size, maxSize))
	now := time.Now()
	if p := s.currentPlan(now); p != nil && offset == 0 {
		p.asked(c.name, batch.String(), len(page.Messages), now)
	}
	if !isKnown && createdAt(batch).Before(s.startedAt) {
		// It may have been accepted before the restart, so "nobody" would be a lie.
		refuse(w, http.StatusServiceUnavailable, 20503, "Records are not available")
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func number(text string, fallback int) (int, error) {
	if text == "" {
		return fallback, nil
	}
	n, err := strconv.ParseUint(text, 10, 31)
	return int(n), err //nolint:gosec // limited to 31 bits above
}

// createdAt reads the time inside a version 7 UUID.
func createdAt(id uuid.UUID) time.Time {
	var ms int64
	for _, b := range id[:6] {
		ms = ms<<8 | int64(b)
	}
	return time.UnixMilli(ms)
}

func (s *Server) setScenario(w http.ResponseWriter, r *http.Request) {
	var next scenario
	if err := json.UnmarshalRead(r.Body, &next, json.RejectUnknownMembers(true)); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	c, ok := s.channels[next.Channel]
	if !ok {
		http.Error(w, "unknown channel", http.StatusBadRequest)
		return
	}
	c.set(&next)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) clearScenarios(w http.ResponseWriter, _ *http.Request) {
	for _, c := range s.channels {
		c.set(nil)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) received(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, append(s.channels["sms"].all(), s.channels["email"].all()...))
}

func refuse(w http.ResponseWriter, status, code int, message string) {
	writeJSON(w, status, errorBody{Errors: []requestError{{Code: code, Message: message}}})
}

func respond(w http.ResponseWriter, answer scenarioResponse) {
	if answer.RetryAfter != "" {
		w.Header().Set("Retry-After", answer.RetryAfter)
	}
	if answer.Body == "" {
		refuse(w, answer.Status, answer.Status, http.StatusText(answer.Status))
		return
	}
	w.WriteHeader(answer.Status)
	_, _ = w.Write([]byte(answer.Body))
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.MarshalWrite(w, body)
}
