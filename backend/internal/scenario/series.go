package scenario

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"go.uber.org/zap"

	"smart-campaign-composer/internal/domain"
)

// presetAll asks for all presets one after the other.
const presetAll = "all"

// series plays all presets, the short ones first. A bad result does not end it, and nothing is repeated by
// itself: a repeat could hide a real bug.
type series struct {
	*Runner
	id    RunID
	began time.Time

	mu         sync.Mutex
	owner      domain.OwnerID // never stored and never logged
	children   []*run         // in the order they were played
	isStopping bool
	end        *ending
	endedAt    time.Time
	waitingFor string
	changed    chan struct{}
	interrupt  context.CancelCauseFunc
}

func newSeries(r *Runner, id RunID, began time.Time) *series {
	return &series{Runner: r, id: id, began: began, changed: make(chan struct{})}
}

// seriesState is what a series shows. The live stream sends exactly the same.
type seriesState struct {
	summary
	ServerTime time.Time `json:"server_time"`
	WaitingFor string    `json:"waiting_for,omitzero"`
	Total      int       `json:"total"`
	Runs       []summary `json:"runs"`
	// Current is the run that plays now.
	Current *state `json:"current"`
}

func bySeconds() []Preset {
	return slices.SortedStableFunc(slices.Values(presets), func(a, b Preset) int { return a.Seconds - b.Seconds })
}

func (s *series) apply(e entry) {
	switch {
	case e.Todo == stepStop:
		s.isStopping = true
	case e.End != nil:
		s.end, s.endedAt = e.End, e.At
	}
}

func (s *series) write(e entry) error {
	e.At = time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.journal.add(s.id, e); err != nil {
		return err
	}
	s.apply(e)
	s.touchLocked()
	return nil
}

func (s *series) touchLocked() {
	close(s.changed)
	s.changed = make(chan struct{})
}

func (s *series) touch() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.touchLocked()
}

func (s *series) nextState() <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.changed
}

func (s *series) isOver() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.end != nil
}

func (s *series) wait(what string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.waitingFor != what {
		s.waitingFor = what
		s.touchLocked()
	}
}

func (s *series) played() []*run {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.children)
}

// view never holds its own lock while it reads a run: a run that changes calls the series.
func (s *series) view(reader domain.OwnerID) any { return s.state(reader) }

func (s *series) state(reader domain.OwnerID) seriesState {
	s.mu.Lock()
	next := seriesState{
		summary:    summary{ID: s.id, Preset: presetAll, Status: running, StartedAt: s.began},
		ServerTime: time.Now(), WaitingFor: s.waitingFor, Total: len(presets), Runs: []summary{},
	}
	if s.end != nil {
		next.Status, next.Reason, next.EndedAt, next.WaitingFor = s.end.Status, s.end.Reason, new(s.endedAt), ""
	}
	children := slices.Clone(s.children)
	s.mu.Unlock()
	var results []verdict
	for _, child := range children {
		now := child.state(reader)
		next.Runs = append(next.Runs, now.summary)
		results = append(results, verdict{Result: now.Result})
		if now.Status == running {
			next.Current = &now
		}
	}
	next.Result = worst(results)
	return next
}

func (s *series) visitor() domain.OwnerID {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.owner
}

// setOwner is for the run that plays now too: it may wait for its owner after a restart.
func (s *series) setOwner(owner domain.OwnerID) {
	s.mu.Lock()
	s.owner = owner
	s.mu.Unlock()
	for _, child := range s.played() {
		if !child.isOver() && child.visitor().IsZero() {
			child.setOwner(owner)
		}
	}
}

// findOwner asks the campaigns that the series opened before a restart.
func (s *series) findOwner(ctx context.Context) (domain.OwnerID, bool, error) {
	if owner := s.visitor(); !owner.IsZero() {
		return owner, true, nil
	}
	for _, child := range s.played() {
		if owner, isFound, err := s.database.owner(ctx, child.start.Campaign); isFound || err != nil {
			return owner, isFound, err
		}
	}
	return domain.OwnerID{}, false, nil
}

// stop ends the run that plays and cancels the rest.
func (s *series) stop() error {
	if s.isOver() {
		return errNotRunning
	}
	if err := s.write(entry{Todo: stepStop}); err != nil {
		return err
	}
	s.mu.Lock()
	if s.interrupt != nil {
		s.interrupt(errStopRequested)
	}
	s.mu.Unlock()
	for _, child := range s.played() {
		if err := child.stopAlone(); err != nil && !errors.Is(err, errNotRunning) {
			return err
		}
	}
	return nil
}

// play goes on after the last preset that was played. When the process stops it leaves the series open.
func (s *series) play(process context.Context) {
	ctx, interrupt := context.WithCancelCause(process)
	defer interrupt(nil)
	s.mu.Lock()
	s.interrupt = interrupt
	if s.isStopping {
		interrupt(errStopRequested)
	}
	s.mu.Unlock()
	for _, preset := range bySeconds() {
		isPlayed := slices.ContainsFunc(s.played(), func(r *run) bool { return r.start.Preset == preset.ID })
		if isPlayed {
			continue
		}
		if err := s.playNext(ctx, process, preset); err != nil {
			break
		}
	}
	if process.Err() != nil {
		return
	}
	end := ending{Status: finished}
	s.mu.Lock()
	if s.isStopping {
		end.Status = stopped
	}
	s.mu.Unlock()
	for s.write(entry{End: &end}) != nil {
		s.log.Error("end of a series not stored")
		if pause(process, readEvery) != nil {
			return
		}
	}
}

// playNext waits until no other campaign is on its way and plays one run to its end.
func (s *series) playNext(ctx, process context.Context, preset Preset) error {
	defer s.wait("")
	var next *run
	for {
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		isBusy, err := s.database.isBusy(ctx)
		if err == nil && !isBusy {
			wish := start{Run: domain.NewID[runTag](), Preset: preset.ID, Faults: preset.Faults, Series: s.id}
			if next, err = s.open(ctx, wish, s.visitor()); err == nil {
				break
			}
		}
		if isBusy {
			s.wait(errCampaignActive.Code)
		} else if ctx.Err() == nil {
			s.log.Warn("the next run of the series cannot start yet", zap.Error(err))
		}
		_ = pause(ctx, readEvery)
	}
	s.wait("")
	// A stop that came before the run was known to the series did not reach it.
	s.mu.Lock()
	isStopping := s.isStopping
	s.mu.Unlock()
	if isStopping {
		if err := next.stopAlone(); err != nil {
			return err
		}
	}
	next.play(process)
	return process.Err()
}
