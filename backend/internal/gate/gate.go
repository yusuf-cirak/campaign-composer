// Package gate is the only code that reaches Docker. It kills services on a fixed list for a time on a
// fixed list, and starts them again by itself, even if the caller dies in the meantime.
package gate

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"

	"smart-campaign-composer/internal/infrastructure/config"
)

const workerService = "worker"

var (
	services  = []string{"api", "postgres", "valkey", workerService}
	durations = []time.Duration{30 * time.Second, time.Minute, 5 * time.Minute}
)

var (
	errNotAllowed = errors.New("gate: this service, time or target is not on the list")
	errNotRunning = errors.New("gate: not enough running containers")
	errGone       = errors.New("gate: the container does not exist any more")
)

// Gate kills and starts containers of one Compose project.
type Gate struct {
	cfg       config.Gate
	docker    *docker
	log       *zap.Logger
	durations []time.Duration

	// changing is held during Docker calls on purpose: two kills must not pick the same container, and a
	// reopening must not meet a kill halfway.
	changing sync.Mutex
	closed   map[string]closing // by container ID
	// isSwept is false until the containers that were closed before this process started have been opened.
	isSwept bool
}

func New(cfg config.Gate, socket string, log *zap.Logger) *Gate {
	return &Gate{
		cfg:       cfg,
		docker:    newDocker(socket, cfg.Project),
		log:       log,
		durations: durations,
		closed:    map[string]closing{},
	}
}

// closing says when a closed container starts again.
type closing struct {
	service  string
	reopenAt time.Time
}

// target says what to kill: Count running containers of a service, or the one container of a worker,
// given by its name in River.
type target struct {
	Service string `json:"service"`
	Count   int    `json:"count"`
	Worker  string `json:"worker"`
	Seconds int    `json:"seconds"`
}

func (g *Gate) check(t target) error {
	isListed := slices.Contains(services, t.Service) &&
		slices.Contains(g.durations, time.Duration(t.Seconds)*time.Second)
	isByName := t.Count == 0 && t.Worker != "" && t.Service == workerService
	isByCount := t.Count > 0 && t.Worker == ""
	if !isListed || (!isByName && !isByCount) {
		return errNotAllowed
	}
	return nil
}

// kill returns the short IDs of the killed containers and the time at which they start again.
func (g *Gate) kill(ctx context.Context, t target) ([]string, time.Time, error) {
	if err := g.check(t); err != nil {
		return nil, time.Time{}, err
	}
	g.changing.Lock()
	defer g.changing.Unlock()
	// Otherwise the first turn of Reopen would take this kill for one of an earlier gate.
	if !g.isSwept {
		if err := g.markClosed(ctx); err != nil {
			return nil, time.Time{}, err
		}
	}
	all, err := g.docker.containers(ctx)
	if err != nil {
		return nil, time.Time{}, err
	}
	chosen, err := choose(all, t)
	if err != nil {
		return nil, time.Time{}, err
	}
	length := time.Duration(t.Seconds) * time.Second
	ids := make([]string, 0, len(chosen))
	for _, c := range chosen {
		// Noted before the kill: if its answer is lost, the container must still come back.
		g.closed[c.ID] = closing{service: c.service, reopenAt: time.Now().Add(length)}
		if err := g.docker.kill(ctx, c); err != nil {
			return nil, time.Time{}, err
		}
		ids = append(ids, c.shortID())
		g.log.Info("service killed", zap.String("service", c.service), zap.String("container", c.shortID()),
			zap.Duration("closed_for", length))
	}
	reopenAt := time.Now().Add(length)
	for _, c := range chosen {
		g.closed[c.ID] = closing{service: c.service, reopenAt: reopenAt}
	}
	return ids, reopenAt, nil
}

func choose(all []container, t target) ([]container, error) {
	// River names a worker "<host>_<start time>", and Docker makes the short ID the host name.
	host, _, _ := strings.Cut(t.Worker, "_")
	var chosen []container
	isKnown := false
	for _, c := range all {
		if c.service != t.Service || (t.Worker != "" && c.shortID() != host) {
			continue
		}
		isKnown = true
		if c.State == "running" {
			chosen = append(chosen, c)
		}
	}
	if !isKnown {
		return nil, errNotAllowed
	}
	want := max(t.Count, 1)
	if len(chosen) < want {
		return nil, errNotRunning
	}
	return chosen[:want], nil
}

// openAll starts every closed container of the allowed services.
func (g *Gate) openAll(ctx context.Context) error {
	g.changing.Lock()
	defer g.changing.Unlock()
	if err := g.markClosed(ctx); err != nil {
		return err
	}
	return g.openDue(ctx, time.Now())
}

// markClosed makes every closed container due now. The caller holds changing.
func (g *Gate) markClosed(ctx context.Context) error {
	all, err := g.docker.containers(ctx)
	if err != nil {
		return err
	}
	for _, c := range all {
		if c.State == "exited" {
			g.closed[c.ID] = closing{service: c.service, reopenAt: time.Now()}
		}
	}
	g.isSwept = true
	return nil
}

// openDue starts the containers whose time is over. What fails stays due. The caller holds changing.
func (g *Gate) openDue(ctx context.Context, now time.Time) error {
	var failures []error
	for id, c := range g.closed {
		if c.reopenAt.After(now) {
			continue
		}
		err := g.docker.start(ctx, id)
		switch {
		case err == nil:
			g.log.Info("service opened", zap.String("service", c.service), zap.String("container", container{ID: id}.shortID()))
			delete(g.closed, id)
		case errors.Is(err, errGone):
			delete(g.closed, id) // removed in the meantime, for example by a new `docker compose up`
		default:
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

// Reopen opens what an earlier gate left closed, and then every container whose time is over, until ctx ends.
func (g *Gate) Reopen(ctx context.Context) error {
	const interval = 500 * time.Millisecond
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	isFailing := false
	for {
		err := g.reopen(ctx)
		if ctx.Err() != nil {
			return nil
		}
		// Once per outage: without a socket this fails on every turn.
		if err != nil && !isFailing {
			g.log.Warn("services cannot be opened, trying again", zap.Error(err))
		}
		isFailing = err != nil
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

func (g *Gate) reopen(ctx context.Context) error {
	g.changing.Lock()
	defer g.changing.Unlock()
	if !g.isSwept {
		if err := g.markClosed(ctx); err != nil {
			return err
		}
	}
	return g.openDue(ctx, time.Now())
}

// containerStatus is what the runner sees of one container.
type containerStatus struct {
	Service   string    `json:"service"`
	ID        string    `json:"id"`
	IsRunning bool      `json:"is_running"`
	IsHealthy bool      `json:"is_healthy"`
	StartedAt time.Time `json:"started_at,omitzero"`
	DiedAt    time.Time `json:"died_at,omitzero"`
}

func (g *Gate) status(ctx context.Context) ([]containerStatus, error) {
	all, err := g.docker.containers(ctx)
	if err != nil {
		return nil, err
	}
	statuses := make([]containerStatus, 0, len(all))
	for _, c := range all {
		state, err := g.docker.inspect(ctx, c)
		if errors.Is(err, errGone) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("reading the status: %w", err)
		}
		statuses = append(statuses, containerStatus{
			Service:   c.service,
			ID:        c.shortID(),
			IsRunning: state.Running,
			IsHealthy: state.Running && (state.Health == nil || state.Health.Status == "healthy"),
			StartedAt: state.StartedAt,
			DiedAt:    state.FinishedAt,
		})
	}
	return statuses, nil
}
