package scenario

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"go.uber.org/zap"

	"smart-campaign-composer/internal/domain"
)

const (
	pingEvery = 15 * time.Second
	// stateGap keeps several changes at the same moment from becoming several messages.
	stateGap = 200 * time.Millisecond
)

// hosts are the names a page of this application can have. Another name that points to this computer
// belongs to a foreign page (DNS rebinding).
var hosts = []string{"localhost", "127.0.0.1", "web"}

// errForbidden has no kind of its own in the domain: only the outermost layer refuses callers.
var errForbidden = errors.New("scenario: foreign host or origin")

type meta struct {
	IsDockerAvailable bool   `json:"is_docker_available"`
	Blocker           string `json:"blocker,omitzero"` // why no run can start now
	GrafanaPort       int    `json:"grafana_port"`
	// What the screen offers.
	Promises   []string    `json:"promises"`    // of every run
	AIPromises []string    `json:"ai_promises"` // instead of them, when the faults are the AI's
	Faults     []faultMeta `json:"faults"`
	Moments    []string    `json:"moments"` // of a worker's death
	Workers    int         `json:"workers"` // as many can die
	Presets    []Preset    `json:"presets"`
}

type faultMeta struct {
	Kind      string           `json:"kind"`
	Title     string           `json:"title"`
	Channels  []domain.Channel `json:"channels"`
	Durations []int            `json:"durations"` // in seconds; empty when a number of people is hit
	Promises  []string         `json:"promises"`
	// IsDeath: it needs Docker.
	IsDeath bool `json:"is_death"`
	IsOfAI  bool `json:"is_of_ai"`
	// IsBlocking: nobody is accepted until it is over.
	IsBlocking bool `json:"is_blocking"`
}

type summary struct {
	ID        RunID      `json:"id"`
	Preset    string     `json:"preset"`
	Status    string     `json:"status"`
	SeriesID  RunID      `json:"series_id,omitzero"`
	Reason    string     `json:"reason,omitzero"`
	Result    string     `json:"result,omitzero"` // of the worst promise
	StartedAt time.Time  `json:"started_at"`
	EndedAt   *time.Time `json:"ended_at"`
}

// listed is a row of the history. A series is one row that holds its runs.
type listed struct {
	summary
	Total int       `json:"total,omitzero"`
	Runs  []summary `json:"runs,omitzero"`
}

// state is everything about a run. The live stream sends exactly the same.
type state struct {
	summary
	ServerTime time.Time          `json:"server_time"`
	ZeroAt     *time.Time         `json:"zero_at"` // the times of the faults count from here
	WaitingFor string             `json:"waiting_for,omitzero"`
	CampaignID *domain.CampaignID `json:"campaign_id"` // only for the browser that started the run
	Numbers    *numbers           `json:"numbers"`
	Faults     []Fault            `json:"faults"`
	Services   []container        `json:"services"`
	Events     []Event            `json:"events"`
	Promises   []verdict          `json:"promises"`
	Received   []received         `json:"received"` // empty before the judgement
}

type beginRequest struct {
	ID     RunID   `json:"id"`
	Preset string  `json:"preset"`
	Faults []Fault `json:"faults"`
}

// wish turns the request into a run. A preset brings its own faults.
func (b beginRequest) wish() (start, error) {
	if _, err := domain.ParseV7[runTag](b.ID.String()); err != nil {
		return start{}, domain.ErrInvalidRequest
	}
	s := start{Run: b.ID, Preset: b.Preset, Faults: b.Faults}
	if b.Preset == presetAll && len(b.Faults) == 0 {
		return s, nil
	}
	if b.Preset != "" {
		i := slices.IndexFunc(presets, func(p Preset) bool { return p.ID == b.Preset })
		if i < 0 || len(b.Faults) > 0 {
			return start{}, domain.ErrInvalidRequest
		}
		s.Faults = presets[i].Faults
	}
	return s, check(s.Faults)
}

func (r *Runner) handler() http.Handler {
	mux := http.NewServeMux()
	handle := func(pattern string, do func(http.ResponseWriter, *http.Request) error) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, request *http.Request) {
			begin := time.Now()
			err := do(w, request)
			if err != nil {
				r.refuse(w, err)
			}
			r.log.Info("http request", zap.String("route", pattern), zap.Bool("is_refused", err != nil),
				zap.Duration("took", time.Since(begin)))
		})
	}
	handle("GET /api/scenario/meta", r.handleMeta)
	handle("GET /api/scenario/runs", r.handleRuns)
	handle("POST /api/scenario/runs", r.handleBegin)
	handle("GET /api/scenario/runs/{id}", r.handleRun)
	handle("GET /api/scenario/runs/{id}/events", r.handleEvents)
	handle("POST /api/scenario/runs/{id}/stop", r.handleStop)
	handle("/", func(http.ResponseWriter, *http.Request) error { return domain.ErrNotFound })
	return http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		if !isOurs(request) {
			r.refuse(w, errForbidden)
			return
		}
		mux.ServeHTTP(w, request)
	})
}

// isOurs lets only pages of this application in. A run breaks the running system, so an equal name in
// Origin and Host is not enough: the name itself must be known.
func isOurs(r *http.Request) bool {
	host := r.Host
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	if !slices.Contains(hosts, strings.ToLower(host)) {
		return false
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true // browsers always send it with POST
	}
	parsed, err := url.Parse(origin)
	return err == nil && strings.EqualFold(parsed.Host, r.Host)
}

// Serve answers until ctx ends. Open streams end with it.
func (r *Runner) Serve(ctx context.Context) error {
	return serve(ctx, r.cfg.HTTPAddr, r.handler())
}

func serve(ctx context.Context, addr string, handler http.Handler) error {
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("listening on %s: %w", addr, err)
	}
	server := &http.Server{
		Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second,
		BaseContext: func(net.Listener) context.Context { return ctx },
	}
	defer context.AfterFunc(ctx, func() { _ = server.Close() })()
	if err := server.Serve(listener); ctx.Err() == nil {
		return fmt.Errorf("serving http: %w", err)
	}
	return nil
}

// offers is the part of the answer that never changes.
func offers() meta {
	answer := meta{Moments: moments, Workers: mostWorkers, Presets: presets}
	for _, p := range catalog {
		answer.Promises = append(answer.Promises, p.name)
	}
	for _, p := range aiCatalog {
		answer.AIPromises = append(answer.AIPromises, p.name)
	}
	for _, s := range specs {
		offered := []int{}
		if s.lasts {
			offered = durations
		}
		if s.kind == apiDeath {
			offered = durations[1:] // half a minute is for the end-to-end test only
		}
		answer.Faults = append(answer.Faults, faultMeta{
			Kind: s.kind, Title: s.title, Channels: append([]domain.Channel{}, s.channels...), Durations: offered,
			Promises: s.promises, IsDeath: s.service != "", IsOfAI: s.ofAI,
			IsBlocking: s.blocks || s.kind == workerDeath || s.kind == postgresDeath,
		})
	}
	return answer
}

func (r *Runner) handleMeta(w http.ResponseWriter, request *http.Request) error {
	answer := offers()
	answer.GrafanaPort, answer.IsDockerAvailable = r.cfg.GrafanaPort, r.hasDocker(request.Context())
	var known *domain.Error
	if err := r.blocker(request.Context()); errors.As(err, &known) {
		answer.Blocker = known.Code
	} else if err != nil {
		return err
	}
	return writeJSON(w, answer)
}

func (r *Runner) handleRuns(w http.ResponseWriter, _ *http.Request) error {
	list := []listed{}
	for _, known := range r.all() {
		if known.series == nil {
			list = append(list, listed{summary: known.state(domain.OwnerID{}).summary})
		}
	}
	for _, known := range r.allSeries() {
		now := known.state(domain.OwnerID{})
		list = append(list, listed{summary: now.summary, Total: now.Total, Runs: now.Runs})
	}
	slices.SortStableFunc(list, func(a, b listed) int { return b.StartedAt.Compare(a.StartedAt) })
	return writeJSON(w, list)
}

func (r *Runner) handleBegin(w http.ResponseWriter, request *http.Request) error {
	owner, hasOwner := ownerOf(request)
	var body beginRequest
	const maxBody = 16 << 10
	err := json.UnmarshalRead(http.MaxBytesReader(w, request.Body, maxBody), &body, json.RejectUnknownMembers(true))
	if err != nil || !hasOwner {
		return domain.ErrInvalidRequest
	}
	wish, err := body.wish()
	if err != nil {
		return err
	}
	started, err := r.begin(request.Context(), wish, owner)
	if err != nil {
		return err
	}
	return writeJSON(w, started.view(owner))
}

func (r *Runner) handleRun(w http.ResponseWriter, request *http.Request) error {
	known, owner, err := r.target(request)
	if err != nil {
		return err
	}
	return writeJSON(w, known.view(owner))
}

func (r *Runner) handleStop(w http.ResponseWriter, request *http.Request) error {
	known, owner, err := r.target(request)
	if err != nil {
		return err
	}
	if err := known.stop(); err != nil {
		return err
	}
	return writeJSON(w, known.view(owner))
}

// handleEvents starts with the whole state, so a screen that reconnects needs nothing else. It reads only
// this process's memory: the services that a run kills cannot break it.
func (r *Runner) handleEvents(w http.ResponseWriter, request *http.Request) error {
	known, owner, err := r.target(request)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	stream := http.NewResponseController(w)
	send := func(event string, body any) error {
		const patience = 10 * time.Second // for a reader that does not read
		if err := stream.SetWriteDeadline(time.Now().Add(patience)); err != nil {
			return fmt.Errorf("writing a live update: %w", err)
		}
		_, _ = io.WriteString(w, "event: "+event+"\ndata: ")
		if err := json.MarshalWrite(w, body); err != nil {
			return fmt.Errorf("writing a live update: %w", err)
		}
		_, _ = io.WriteString(w, "\n\n")
		return stream.Flush() // reports a reader that left
	}
	ping := time.NewTicker(pingEvery)
	defer ping.Stop()
	for {
		changed := known.nextState()
		if send("state", known.view(owner)) != nil {
			return nil // the reader left
		}
		if pause(request.Context(), stateGap) != nil {
			return nil
		}
	waiting:
		for {
			select {
			case <-request.Context().Done():
				return nil
			case <-changed:
				break waiting
			case <-ping.C:
				if send("ping", struct{}{}) != nil {
					return nil
				}
			}
		}
	}
}

// target finds the run of the address. Every browser may see every run.
func (r *Runner) target(request *http.Request) (playable, domain.OwnerID, error) {
	owner, _ := ownerOf(request)
	id, err := domain.ParseV7[runTag](request.PathValue("id"))
	if err != nil {
		return nil, owner, domain.ErrNotFound
	}
	known, err := r.find(id)
	if err != nil {
		return nil, owner, err
	}
	if past, isRun := known.(*run); isRun && past.visitor().IsZero() && past.isOver() && !owner.IsZero() {
		// After a restart only the campaign knows who started the run. Without Postgres the link is missing.
		if starter, isFound, err := r.database.owner(request.Context(), past.start.Campaign); err == nil && isFound {
			past.setOwner(starter)
		}
	}
	return known, owner, nil
}

func ownerOf(r *http.Request) (domain.OwnerID, bool) {
	var id domain.OwnerID
	cookie, err := r.Cookie(ownerCookie)
	if err != nil || id.UnmarshalText([]byte(cookie.Value)) != nil {
		return domain.OwnerID{}, false
	}
	return id, true
}

// nextState is closed at the next change.
func (r *run) nextState() <-chan struct{} {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.changed
}

func (r *run) view(reader domain.OwnerID) any { return r.state(reader) }

func (r *run) state(reader domain.OwnerID) state {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := state{
		summary:    summary{ID: r.start.Run, Preset: r.start.Preset, SeriesID: r.start.Series, Status: running, StartedAt: r.began},
		ServerTime: time.Now(), WaitingFor: r.waitingFor, Numbers: r.numbers,
		Faults: append([]Fault{}, r.start.Faults...), Services: []container{}, Events: slices.Clone(r.events),
		Promises: []verdict{},
	}
	if r.audit != nil {
		s.Promises, s.Received, s.Result = r.audit.Verdicts, r.audit.Received, worst(r.audit.Verdicts)
	} else if r.end == nil {
		s.Promises = promised(r.start.Faults)
	}
	if !r.zero.IsZero() {
		s.ZeroAt = new(r.zero)
	}
	if !r.owner.IsZero() && r.owner == reader {
		s.CampaignID = new(r.start.Campaign)
	}
	if r.containers != nil {
		s.Services = r.containers.Containers
	}
	if r.end != nil {
		s.Status, s.Reason, s.EndedAt, s.WaitingFor = r.end.Status, r.end.Reason, new(r.endedAt), ""
	}
	return s
}

var statusOf = map[domain.Kind]int{
	domain.Invalid:       http.StatusBadRequest,
	domain.NotFound:      http.StatusNotFound,
	domain.Conflict:      http.StatusConflict,
	domain.Unprocessable: http.StatusUnprocessableEntity,
}

// refuse is the only place that maps errors to HTTP. Unknown errors never show their text.
func (r *Runner) refuse(w http.ResponseWriter, err error) {
	status, code := http.StatusServiceUnavailable, "unavailable"
	var known *domain.Error
	switch {
	case errors.Is(err, errForbidden):
		status, code = http.StatusForbidden, "forbidden"
	case errors.As(err, &known) && statusOf[known.Kind] != 0:
		status, code = statusOf[known.Kind], known.Code
	default:
		r.log.Error("request failed", zap.Error(err))
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.MarshalWrite(w, map[string]string{"code": code})
}

func writeJSON(w http.ResponseWriter, body any) error {
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, body) // the reader left
	return nil
}
