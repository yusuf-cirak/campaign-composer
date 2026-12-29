// Package scenario runs the scenario mode. It opens a real campaign, breaks the real system around it and
// proves from the records whether the promises held. It reads the browser's requests and therefore never
// reaches Docker: only the gate does.
package scenario

import (
	"context"
	"net/http"
	"slices"
	"sync"
	"time"

	"go.uber.org/zap"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/infrastructure/config"
	"smart-campaign-composer/internal/obs"
)

// keptRuns is how many runs stay on the disk.
const keptRuns = 100

var (
	errRunActive      = &domain.Error{Kind: domain.Conflict, Code: "run_active"}
	errCampaignActive = &domain.Error{Kind: domain.Conflict, Code: "campaign_active"}
	errNoDocker       = &domain.Error{Kind: domain.Conflict, Code: "docker_unavailable"}
	errNotRunning     = &domain.Error{Kind: domain.Conflict, Code: "run_not_active"}
)

// Runner owns all runs. At most one of them is active.
type Runner struct {
	cfg             config.Runner
	log             *zap.Logger
	journal         *journal
	database        *database
	api, mock, gate service
	grafana         service
	ownerTime       time.Duration

	// starting is held while Postgres is asked, so that two requests cannot both find the way free.
	starting sync.Mutex

	mu     sync.Mutex
	runs   []*run // the newest first
	series []*series
	queue  chan playable
}

// playable is a run or a series of them.
type playable interface {
	isOver() bool
	play(ctx context.Context)
	stop() error
	visitor() domain.OwnerID
	setOwner(owner domain.OwnerID)
	// nextState is closed at the next change, and view is what a reader sees now.
	nextState() <-chan struct{}
	view(reader domain.OwnerID) any
}

// New reads the stored runs. Close releases the database.
func New(ctx context.Context, cfg config.Runner, log *zap.Logger) (*Runner, error) {
	kept, err := openJournal(cfg.RunsDir)
	if err != nil {
		return nil, err
	}
	stored, err := kept.load()
	if err != nil {
		return nil, err
	}
	db, err := openDatabase(ctx, cfg.DatabaseURL.Reveal())
	if err != nil {
		return nil, err
	}
	r := &Runner{
		cfg: cfg, log: log, journal: kept, database: db, ownerTime: ownerTime,
		api: newService("api", cfg.APIURL), mock: newService("mock-provider", cfg.ProviderURL),
		gate: newService("gate", cfg.GateURL), grafana: newService("grafana", cfg.GrafanaURL), queue: make(chan playable, 1),
	}
	for _, entries := range stored {
		if first := entries[0]; first.Start.Preset == presetAll {
			next := newSeries(r, first.Start.Run, first.At)
			for _, e := range entries {
				next.apply(e)
			}
			r.series = append(r.series, next)
		}
	}
	for _, entries := range stored {
		if entries[0].Start.Preset == presetAll {
			continue
		}
		next := newRun(r, start{})
		for _, e := range entries {
			next.apply(e)
		}
		r.runs = append(r.runs, next)
	}
	for _, next := range slices.Backward(r.runs) {
		if i := slices.IndexFunc(r.series, func(s *series) bool { return s.id == next.start.Series }); i >= 0 {
			next.series = r.series[i]
			next.series.children = append(next.series.children, next)
		}
	}
	return r, obs.ObserveServices(r.services)
}

func (r *Runner) Close() { r.database.pool.Close() }

// Play goes on with the run that the last process left open and then plays what the screens start.
func (r *Runner) Play(ctx context.Context) error {
	for _, open := range slices.Backward(r.all()) {
		if !open.isOver() {
			open.isResumed = true
			open.play(ctx)
		}
	}
	for _, open := range r.allSeries() {
		if !open.isOver() {
			open.play(ctx)
		}
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case next := <-r.queue:
			next.play(ctx)
		}
	}
}

func (r *Runner) all() []*run {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.runs)
}

func (r *Runner) allSeries() []*series {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.series)
}

func (r *Runner) find(id RunID) (playable, error) {
	for _, known := range r.all() {
		if known.start.Run == id {
			return known, nil
		}
	}
	for _, known := range r.allSeries() {
		if known.id == id {
			return known, nil
		}
	}
	return nil, domain.ErrNotFound
}

func (r *Runner) isActive() bool {
	return slices.ContainsFunc(r.all(), func(known *run) bool { return !known.isOver() }) ||
		slices.ContainsFunc(r.allSeries(), func(known *series) bool { return !known.isOver() })
}

// blocker tells why no run can start now.
func (r *Runner) blocker(ctx context.Context) error {
	if r.isActive() {
		return errRunActive
	}
	isBusy, err := r.database.isBusy(ctx)
	if err != nil {
		return err
	}
	if isBusy {
		return errCampaignActive
	}
	return nil
}

func (r *Runner) hasDocker(ctx context.Context) bool {
	var now gateStatus
	return r.gate.call(ctx, http.MethodGet, "/status", nil, nil, &now) == nil && now.IsDockerAvailable
}

func needsDocker(faults []Fault) bool {
	return slices.ContainsFunc(faults, func(f Fault) bool { return f.spec().service != "" })
}

// begin starts a run, or finds the one that an earlier request with the same ID started.
func (r *Runner) begin(ctx context.Context, wish start, owner domain.OwnerID) (playable, error) {
	r.starting.Lock()
	defer r.starting.Unlock()
	if known, err := r.find(wish.Run); err == nil {
		if !known.isOver() && known.visitor().IsZero() {
			known.setOwner(owner)
		}
		return known, nil
	}
	if wish.Preset == presetAll {
		return r.beginAll(wish, owner) // it waits for other campaigns by itself
	}
	if err := r.blocker(ctx); err != nil {
		return nil, err
	}
	if needsDocker(wish.Faults) && !r.hasDocker(ctx) {
		return nil, errNoDocker
	}
	next, err := r.open(ctx, wish, owner)
	if err != nil {
		return nil, err
	}
	r.queue <- next // never blocks: nothing else is active
	return next, nil
}

func (r *Runner) beginAll(wish start, owner domain.OwnerID) (playable, error) {
	if r.isActive() {
		return nil, errRunActive
	}
	next := newSeries(r, wish.Run, time.Now())
	next.owner = owner
	if err := next.write(entry{Start: &wish}); err != nil {
		return nil, err
	}
	r.mu.Lock()
	r.series = append([]*series{next}, r.series...)
	r.mu.Unlock()
	r.queue <- next
	return next, nil
}

// open stores a new run. Somebody has to play it.
func (r *Runner) open(ctx context.Context, wish start, owner domain.OwnerID) (*run, error) {
	wish.Campaign = domain.CampaignID(domain.NewID[runTag]())
	next := newRun(r, wish)
	next.owner = owner
	if err := next.write(entry{Start: &wish}); err != nil {
		return nil, err
	}
	next.happened(ctx, Event{Source: sourceRunner, Kind: "run_started"})
	if i := slices.IndexFunc(r.allSeries(), func(s *series) bool { return s.id == wish.Series }); i >= 0 {
		next.series = r.allSeries()[i]
		next.series.mu.Lock()
		next.series.children = append(next.series.children, next)
		next.series.touchLocked()
		next.series.mu.Unlock()
	}

	r.mu.Lock()
	r.runs = append([]*run{next}, r.runs...)
	var old []*run
	if len(r.runs) > keptRuns {
		old = r.runs[keptRuns:]
		r.runs = slices.Clone(r.runs[:keptRuns])
	}
	var gone []RunID
	for _, past := range old {
		gone = append(gone, past.start.Run)
	}
	r.series = slices.DeleteFunc(slices.Clone(r.series), func(s *series) bool {
		isKept := !s.isOver() || slices.ContainsFunc(r.runs, func(known *run) bool { return known.series == s })
		if !isKept {
			gone = append(gone, s.id)
		}
		return !isKept
	})
	r.mu.Unlock()
	for _, id := range gone {
		if err := r.journal.remove(id); err != nil {
			r.log.Warn("old run not removed", zap.Error(err))
		}
	}
	return next, nil
}

// stop ends a run early, and with it the series it belongs to.
func (r *run) stop() error {
	if r.series != nil && !r.isOver() {
		return r.series.stop()
	}
	return r.stopAlone()
}

// stopAlone may be asked for twice.
func (r *run) stopAlone() error {
	if r.isOver() {
		return errNotRunning
	}
	if isAsked, _ := r.has(stepStop); !isAsked {
		if err := r.write(entry{Todo: stepStop}); err != nil {
			return err
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.interrupt != nil {
		r.interrupt(errStopRequested)
	}
	return nil
}
