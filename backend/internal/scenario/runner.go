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
	ownerTime       time.Duration

	// starting is held while Postgres is asked, so that two requests cannot both find the way free.
	starting sync.Mutex

	mu    sync.Mutex
	runs  []*run // the newest first
	queue chan *run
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
		gate: newService("gate", cfg.GateURL), queue: make(chan *run, 1),
	}
	for _, entries := range stored {
		next := newRun(r, start{})
		for _, e := range entries {
			next.apply(e)
		}
		r.runs = append(r.runs, next)
	}
	return r, nil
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

func (r *Runner) find(id RunID) (*run, error) {
	for _, known := range r.all() {
		if known.start.Run == id {
			return known, nil
		}
	}
	return nil, domain.ErrNotFound
}

// blocker tells why no run can start now.
func (r *Runner) blocker(ctx context.Context) error {
	if slices.ContainsFunc(r.all(), func(known *run) bool { return !known.isOver() }) {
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

// begin starts a run, or finds the one that an earlier request with the same ID started.
func (r *Runner) begin(ctx context.Context, wish start, owner domain.OwnerID) (*run, error) {
	r.starting.Lock()
	defer r.starting.Unlock()
	if known, err := r.find(wish.Run); err == nil {
		if !known.isOver() && known.visitor().IsZero() {
			known.setOwner(owner)
		}
		return known, nil
	}
	if err := r.blocker(ctx); err != nil {
		return nil, err
	}
	if slices.ContainsFunc(wish.Faults, func(f Fault) bool { return f.spec().service != "" }) && !r.hasDocker(ctx) {
		return nil, errNoDocker
	}
	wish.Campaign = domain.CampaignID(domain.NewID[runTag]())
	next := newRun(r, wish)
	next.owner = owner
	if err := next.write(entry{Start: &wish}); err != nil {
		return nil, err
	}
	next.happened(ctx, Event{Source: sourceRunner, Kind: "run_started"})

	r.mu.Lock()
	r.runs = append([]*run{next}, r.runs...)
	var old []*run
	if len(r.runs) > keptRuns {
		old = r.runs[keptRuns:]
		r.runs = slices.Clone(r.runs[:keptRuns])
	}
	r.mu.Unlock()
	for _, past := range old {
		if err := r.journal.remove(past.start.Run); err != nil {
			r.log.Warn("old run not removed", zap.Error(err))
		}
	}
	r.queue <- next // never blocks: no other run is active
	return next, nil
}

// stop ends a run early. Asking twice is fine.
func (r *run) stop() error {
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
