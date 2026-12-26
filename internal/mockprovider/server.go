// Package mockprovider is an SMS and email provider modelled on Twilio. It shares no code with the
// application, as a real outside service would not.
package mockprovider

import (
	"context"
	"crypto/subtle"
	"encoding/json/v2"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"sync"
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
	handler   http.Handler
	client    *http.Client
	channels  map[string]*channel
	startedAt time.Time
	// background ends the waiting webhooks.
	background context.Context //nolint:containedctx // belongs to the process, not to a request
	stop       context.CancelFunc
	reports    sync.WaitGroup
}

func New(cfg config.MockProvider, log *zap.Logger) *Server {
	s := &Server{
		cfg: cfg, log: log, startedAt: time.Now().Truncate(time.Millisecond),
		client: &http.Client{Timeout: 10 * time.Second},
		channels: map[string]*channel{
			"sms": newChannel("sms", cfg.RandomSeed), "email": newChannel("email", cfg.RandomSeed),
		},
	}
	s.background, s.stop = context.WithCancel(context.Background())
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/{channel}/messages", s.guard(s.send))
	mux.HandleFunc("GET /v1/{channel}/messages", s.guard(s.query))
	// The internal network is the only guard of /admin: the port is never published.
	mux.HandleFunc("POST /admin/scenario", s.setScenario)
	mux.HandleFunc("DELETE /admin/scenario", s.clearScenarios)
	mux.HandleFunc("GET /admin/received", s.received)
	s.handler = otelhttp.NewHandler(mux, "mock-provider")
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.handler.ServeHTTP(w, r) }

// Close drops the webhooks still waiting, as a crash would.
func (s *Server) Close() {
	s.stop()
	s.reports.Wait()
}

// Run serves until ctx ends.
func (s *Server) Run(ctx context.Context) error {
	defer s.Close()
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", s.cfg.HTTPAddr)
	if err != nil {
		return fmt.Errorf("listening on %s: %w", s.cfg.HTTPAddr, err)
	}
	server := &http.Server{Handler: s, ReadHeaderTimeout: 5 * time.Second}
	defer context.AfterFunc(ctx, func() { _ = server.Close() })()
	if err := server.Serve(listener); ctx.Err() == nil {
		return fmt.Errorf("serving http: %w", err)
	}
	return nil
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
	messages, fates := c.accept(request, s.cfg.PersonErrors, now)
	s.reportLater(c, messages, fates)
	if answer.NoReply {
		select {
		case <-r.Context().Done():
		case <-s.background.Done():
		}
		panic(http.ErrAbortHandler) // closes the connection without an answer
	}
	writeJSON(w, http.StatusAccepted, accepted{OperationID: uuid.New().String()})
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
