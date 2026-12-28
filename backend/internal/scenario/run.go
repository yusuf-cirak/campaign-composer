package scenario

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.uber.org/zap"

	"smart-campaign-composer/internal/application/composer"
	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/obs"
)

type runTag struct{}

// RunID is made by the screen, so that a repeated request finds its own run.
type RunID = domain.ID[runTag]

// States of a run.
const (
	running  = "running"
	finished = "finished"
	stopped  = "stopped"
)

// What a run waits for.
const (
	waitCampaign = "campaign"
	waitSending  = "sending"
	waitResults  = "results"
	waitAudit    = "audit"
	waitCleanup  = "cleanup"
)

// Reasons why a run ended early.
const (
	endOwnerUnknown      = "owner_unknown" // the runner died before the campaign existed, and nobody asked again
	endCampaignFailed    = "campaign_failed"
	endCampaignLate      = "campaign_not_ready"
	endProviderRestarted = "provider_restarted" // its records, the proof of the run, are gone
	endTimeLimit         = "time_limit"
	endFailed            = "failed"
)

// Steps that change something outside. Each of them may be repeated without a second effect.
const (
	stepOpenCampaign = "open_campaign"
	stepSendPlan     = "send_plan"
	stepLaunch       = "launch"
	stepDeletePlan   = "delete_plan"
	stepOpenServices = "open_services"
	stepCancel       = "cancel_campaign"
	stepStop         = "stop" // asked for by a person
)

const (
	readEvery = time.Second
	// readyTime is enough for two AI calls and their repeats.
	readyTime = 5 * time.Minute
	// ownerTime is how long a run without an owner waits for the screen to repeat its request.
	ownerTime = time.Minute
	// commandTime is how long a step is tried while a service is down.
	commandTime = 6 * time.Minute
)

// Event is a turning point of a run.
type Event struct {
	At      time.Time      `json:"at"`
	Source  string         `json:"source"` // runner, gate, provider or postgres
	Kind    string         `json:"kind"`
	Channel domain.Channel `json:"channel,omitzero"`
	Service string         `json:"service,omitzero"`
}

// run is one scenario. Everything that has to survive a restart is an entry of its file.
type run struct {
	*Runner

	mu      sync.Mutex
	start   start
	began   time.Time
	todo    []string
	done    []string
	zero    time.Time
	boot    string
	events  []Event
	numbers *numbers
	audit   *audit
	end     *ending
	endedAt time.Time
	// The consents of the run's people: every change since the launch, and when they were read last.
	consents     []consentChange
	consentsAt   time.Time
	consentGap   time.Duration
	consentsKept time.Time // the last reading in the file

	// The rest is known only while this process lives.
	isResumed  bool           // an earlier process began the run
	owner      domain.OwnerID // never stored and never logged
	campaign   snapshot
	isBlind    bool // the last look at Postgres failed
	provider   *providerStatus
	providerAt time.Time
	containers *gateStatus
	waitingFor string
	changed    chan struct{} // closed at the next change
	ownerCame  chan struct{}
	interrupt  context.CancelCauseFunc
}

var errStopRequested = errors.New("scenario: a person stopped the run")

// endError ends a run that cannot go on.
type endError struct{ reason string }

func (e *endError) Error() string { return "scenario: " + e.reason }

func newRun(r *Runner, s start) *run {
	return &run{Runner: r, start: s, changed: make(chan struct{}), ownerCame: make(chan struct{}, 1)}
}

// apply takes one entry over. The same entries give the same run after a restart.
func (r *run) apply(e entry) {
	switch {
	case e.Start != nil:
		r.start, r.began = *e.Start, e.At
	case e.Todo != "":
		r.todo = append(r.todo, e.Todo)
	case e.Done != "":
		r.done = append(r.done, e.Done)
	case e.Event != nil:
		r.events = append(r.events, *e.Event)
	case e.Numbers != nil:
		r.numbers = e.Numbers
	case e.Consents != nil:
		r.readConsents(e.Consents)
		r.consentsKept = e.Consents.Through
	case e.Audit != nil:
		r.audit = e.Audit
	case e.End != nil:
		r.end, r.endedAt = e.End, e.At
	}
	if e.Zero != nil {
		r.zero, r.boot, r.consentsAt = *e.Zero, e.Boot, *e.Zero
	}
}

// touch tells the open screens that something changed. The caller holds the lock.
func (r *run) touch() {
	close(r.changed)
	r.changed = make(chan struct{})
}

// write stores an entry first and believes it afterwards. The lock is held while the disk works, so the
// file and the memory keep the same order.
func (r *run) write(e entry) error {
	e.At = time.Now()
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.journal.add(r.start.Run, e); err != nil {
		return err
	}
	r.apply(e)
	r.touch()
	return nil
}

func (r *run) happened(ctx context.Context, e Event) {
	if e.At.IsZero() {
		e.At = time.Now()
	}
	fields := []zap.Field{zap.String("source", e.Source)}
	if e.Channel != "" {
		fields = append(fields, zap.String("channel", string(e.Channel)))
	}
	if e.Service != "" {
		fields = append(fields, zap.String("service", e.Service))
	}
	obs.Event(ctx, r.log, e.Kind, fields...)
	if err := r.write(entry{Event: &e}); err != nil {
		r.log.Error("event of a run not stored", obs.Ctx(ctx), zap.Error(err))
	}
}

func (r *run) wait(what string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.waitingFor != what {
		r.waitingFor = what
		r.touch()
	}
}

func (r *run) isOver() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.end != nil
}

func (r *run) has(step string) (isBegun, isDone bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Contains(r.todo, step), slices.Contains(r.done, step)
}

// step does something outside once. It writes what it is about to do first: without the note a restarted
// runner would not know that it has to look, so nothing is done when the note cannot be stored.
func (r *run) step(ctx context.Context, name string, do func(context.Context) error) error {
	return r.stepWith(ctx, name, entry{}, do)
}

func (r *run) stepWith(ctx context.Context, name string, note entry, do func(context.Context) error) error {
	isBegun, isDone := r.has(name)
	if isDone {
		return nil
	}
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	if !isBegun {
		note.Todo = name
		if err := r.insist(ctx, func(context.Context) error { return r.write(note) }); err != nil {
			return err
		}
	}
	if err := r.insist(ctx, do); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return r.write(entry{Done: name})
}

// insist repeats until it works: services are down during a run on purpose. A command on its way is not
// cut off when the run is stopped, because its effect would then be unknown.
func (r *run) insist(ctx context.Context, do func(context.Context) error) error {
	for end := time.Now().Add(commandTime); ; {
		err := do(context.WithoutCancel(ctx))
		var final *endError
		if err == nil || errors.As(err, &final) || time.Now().After(end) {
			return err
		}
		if err := pause(ctx, readEvery); err != nil {
			return err
		}
	}
}

func pause(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return context.Cause(ctx)
	case <-time.After(d):
		return nil
	}
}

// play runs from wherever the file ends to the end of the run. When the process stops it leaves the run
// open, and the next process goes on.
func (r *run) play(process context.Context) {
	process = obs.With(process, obs.Campaign(r.start.Campaign), attribute.Stringer("run_id", r.start.Run))
	ctx, interrupt := context.WithCancelCause(process)
	defer interrupt(nil)
	r.mu.Lock()
	r.interrupt = interrupt
	r.mu.Unlock()
	if isAsked, _ := r.has(stepStop); isAsked {
		interrupt(errStopRequested)
	}
	watching, stopWatching := context.WithCancel(process)
	var watchers sync.WaitGroup
	defer watchers.Wait()
	defer stopWatching()
	for _, look := range []func(context.Context){r.lookAtDatabase, r.lookAtProvider, r.lookAtGate, r.lookAtConsents} {
		watchers.Go(func() {
			for look(watching); pause(watching, readEvery) == nil; {
				look(watching)
			}
		})
	}

	end, err := r.outcome(ctx)
	if process.Err() != nil {
		return
	}
	if err != nil {
		r.log.Error("the run could not go on", obs.Ctx(ctx), zap.Error(err))
	}
	r.wait(waitCleanup)
	if err := r.cleanUp(process); err != nil {
		if process.Err() != nil {
			return
		}
		r.log.Error("the run could not be cleaned up", obs.Ctx(ctx), zap.Error(err))
	}
	r.finish(process, end)
}

// outcome plays the run to its end and judges it. The judgement is made once: the cleaning up changes what
// it was made of.
func (r *run) outcome(ctx context.Context) (ending, error) {
	r.mu.Lock()
	made := r.audit
	r.mu.Unlock()
	if made != nil {
		return ending{Status: finished, Reason: made.Reason}, nil
	}
	err := r.perform(ctx)
	next := audit{}
	var early *endError
	switch {
	case errors.As(err, &early):
		next.Reason, err = early.reason, nil
	case err != nil && !errors.Is(err, errStopRequested):
		next.Reason = endFailed
	}
	if !errors.Is(err, errStopRequested) {
		next.Verdicts = r.judged(ctx, next.Reason)
	}
	if errors.Is(context.Cause(ctx), errStopRequested) {
		return ending{Status: stopped}, nil // a stopped run promises nothing
	}
	if ctx.Err() != nil {
		return ending{}, context.Cause(ctx)
	}
	return ending{Status: finished, Reason: next.Reason}, errors.Join(err, r.write(entry{Audit: &next}))
}

func (r *run) judged(ctx context.Context, reason string) []verdict {
	if reason != "" && reason != endTimeLimit {
		return nothingTested(reason)
	}
	r.wait(waitAudit)
	var found *evidence
	if err := r.insist(ctx, func(ctx context.Context) (err error) {
		found, err = r.collect(ctx)
		return err
	}); err != nil {
		if ctx.Err() == nil {
			r.log.Error("the evidence of a run is not readable", obs.Ctx(ctx), zap.Error(err))
		}
		return nothingTested(untestedNoEvidence)
	}
	list := judge(found)
	r.happened(ctx, Event{Source: "runner", Kind: "promises_checked"})
	return list
}

func (r *run) finish(ctx context.Context, end ending) {
	r.mu.Lock()
	last := &numbers{ReadAt: r.campaign.at, Channels: r.campaign.channels}
	r.mu.Unlock()
	if len(last.Channels) > 0 {
		if err := r.write(entry{Numbers: last}); err != nil {
			r.log.Error("numbers of a run not stored", obs.Ctx(ctx), zap.Error(err))
		}
	}
	if len(r.eventsOf("run_ended")) == 0 {
		r.happened(ctx, Event{Source: "runner", Kind: "run_ended"})
	}
	// Without its last line the run would start again with the next process, so this one is insisted on.
	if err := r.insist(ctx, func(context.Context) error { return r.write(entry{End: &end}) }); err != nil {
		r.log.Error("end of a run not stored", obs.Ctx(ctx), zap.Error(err))
		if ctx.Err() == nil {
			r.mu.Lock()
			r.apply(entry{At: time.Now(), End: &end}) // otherwise no other run could start
			r.touch()
			r.mu.Unlock()
		}
	}
}

func (r *run) perform(ctx context.Context) error {
	r.wait(waitCampaign)
	if err := r.openCampaign(ctx); err != nil {
		return err
	}
	if err := r.untilReady(ctx); err != nil {
		return err
	}
	if err := r.launch(ctx); err != nil {
		return err
	}
	return r.follow(ctx)
}

// openCampaign uses the ordinary API, as the browser that started the run. Its ID is fixed beforehand, so
// a repeated request finds the same campaign.
func (r *run) openCampaign(ctx context.Context) error {
	if _, isDone := r.has(stepOpenCampaign); isDone {
		return r.findOwner(ctx)
	}
	return r.step(ctx, stepOpenCampaign, func(context.Context) error {
		if err := r.findOwner(ctx); err != nil {
			return err
		}
		return r.api.call(ctx, http.MethodPost, "/api/campaigns", asVisitor(r.visitor(), r.start.Campaign.String()),
			map[string]string{"prompt": composer.Scenario.Prompt}, nil)
	})
}

func (r *run) visitor() domain.OwnerID {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.owner
}

// setOwner remembers who started the run, in this process only.
func (r *run) setOwner(owner domain.OwnerID) {
	r.mu.Lock()
	r.owner = owner
	r.touch()
	r.mu.Unlock()
	select {
	case r.ownerCame <- struct{}{}:
	default:
	}
}

// findOwner learns after a restart who started the run. The campaign knows it; before the campaign exists
// only the screen does, which repeats a request that got no answer.
func (r *run) findOwner(ctx context.Context) error {
	for end := time.Now().Add(r.ownerTime); r.visitor().IsZero(); {
		owner, isFound, err := r.database.owner(ctx, r.start.Campaign)
		if isFound {
			r.setOwner(owner)
			return nil
		}
		if err == nil && time.Now().After(end) {
			return &endError{endOwnerUnknown}
		}
		select {
		case <-ctx.Done():
			return context.Cause(ctx)
		case <-r.ownerCame:
		case <-time.After(readEvery):
		}
	}
	return nil
}

func (r *run) untilReady(ctx context.Context) error {
	for end := time.Now().Add(readyTime); ; {
		c := r.seen()
		switch {
		case c.isLaunched(), c.isReady():
			return nil
		case c.ai.status == domain.GenerationFailed && r.mayRetry(c.ai):
			if err := r.retry(ctx, c.ai); err != nil {
				return err
			}
		case c.status == domain.CampaignFailed, c.status == domain.CampaignRejected, c.ai.status == domain.GenerationFailed:
			return &endError{endCampaignFailed}
		case time.Now().After(end):
			return &endError{endCampaignLate}
		}
		if err := r.nextChange(ctx); err != nil {
			return err
		}
	}
}

// mayRetry: the free AI lives in this process, so a runner that dies takes the answers with it. The next
// one does what a person would do.
func (r *run) mayRetry(g generation) bool {
	const mostRuns = 4 // a runner that dies again and again gives up
	return r.isResumed && g.runs < mostRuns
}

func (r *run) retry(ctx context.Context, g generation) error {
	step := fmt.Sprintf("retry_%s_%d", g.id, g.runs)
	if _, isDone := r.has(step); isDone {
		return nil // what was read is older than the retry
	}
	err := r.step(ctx, step, func(ctx context.Context) error {
		if err := r.findOwner(ctx); err != nil {
			return err
		}
		path := fmt.Sprintf("/api/campaigns/%s/generations/%s/retry", r.start.Campaign, g.id)
		err := r.api.call(ctx, http.MethodPost, path, asVisitor(r.visitor(), ""), map[string]int{"run": g.runs}, nil)
		if isRefused(err, domain.ErrGenerationInProgress.Code, domain.ErrStaleVersion.Code) {
			return nil // an earlier request got through
		}
		return err
	})
	if err == nil {
		r.happened(ctx, Event{Source: "runner", Kind: "retried"})
	}
	return err
}

func (r *run) seen() snapshot {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.campaign
}

// nextChange waits until something changed, or a moment has passed.
func (r *run) nextChange(ctx context.Context) error {
	r.mu.Lock()
	changed := r.changed
	r.mu.Unlock()
	select {
	case <-ctx.Done():
		return context.Cause(ctx)
	case <-changed:
	case <-time.After(readEvery):
	}
	return nil
}

// launch sends the plan first: from then on nothing goes wrong at the provider by chance.
func (r *run) launch(ctx context.Context) error {
	if isBegun, _ := r.has(stepSendPlan); !isBegun {
		var now providerStatus
		err := r.insist(ctx, func(ctx context.Context) error {
			return r.mock.call(ctx, http.MethodGet, "/admin/plan", nil, nil, &now)
		})
		if err != nil {
			return err
		}
		note := entry{Zero: new(time.Now()), Boot: now.BootID}
		if err := r.stepWith(ctx, stepSendPlan, note, r.sendPlan); err != nil {
			return err
		}
	} else if err := r.step(ctx, stepSendPlan, r.sendPlan); err != nil {
		return err
	}
	if _, isDone := r.has(stepLaunch); isDone {
		return nil
	}
	if err := r.step(ctx, stepLaunch, func(ctx context.Context) error {
		c := r.seen()
		err := r.api.call(ctx, http.MethodPost, "/api/campaigns/"+r.start.Campaign.String()+"/launch",
			asVisitor(r.visitor(), ""), map[string]int64{"version": c.version}, nil)
		if isRefused(err, domain.ErrAlreadyLaunched.Code) {
			return nil
		}
		return err
	}); err != nil {
		return err
	}
	r.happened(ctx, Event{Source: "runner", Kind: "launched"})
	return nil
}

// limit is when the run ends at the latest.
func (r *run) limit() time.Time {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.zero.Add(r.cfg.SettleTime)
}

func (r *run) sendPlan(ctx context.Context) error {
	return r.mock.call(ctx, http.MethodPut, "/admin/plan", nil, providerPlan{
		ID: r.start.Run.String(), EndsAt: r.limit(), Faults: []providerFault{},
	}, nil)
}

// follow waits for silence: everybody has a final result and nothing is on its way any more.
func (r *run) follow(ctx context.Context) error {
	for {
		r.mu.Lock()
		c, provider := r.campaign, r.provider
		isCurrent := time.Since(r.providerAt) < 5*readEvery
		isRestarted := provider != nil && provider.BootID != r.boot
		r.mu.Unlock()
		switch isSent := c.status == domain.CampaignCompleted; {
		case isRestarted:
			return &endError{endProviderRestarted}
		case isSent && c.open == 0 && c.unread == 0 && isCurrent && provider.isSilent():
			return nil
		case time.Now().After(r.limit()):
			return &endError{endTimeLimit}
		case isSent:
			r.wait(waitResults)
		default:
			r.wait(waitSending)
		}
		if err := r.nextChange(ctx); err != nil {
			return err
		}
	}
}

func (s *providerStatus) isSilent() bool {
	return s.WaitingWebhooks == 0 && (s.Plan == nil || s.Plan.WaitingRequests == 0)
}

// cleanUp leaves the application as a run found it. A campaign that still runs would block the next run.
func (r *run) cleanUp(ctx context.Context) error {
	return errors.Join(
		r.step(ctx, stepDeletePlan, func(ctx context.Context) error {
			return r.mock.call(ctx, http.MethodDelete, "/admin/plan", nil, nil, nil)
		}),
		r.step(ctx, stepOpenServices, func(ctx context.Context) error {
			err := r.gate.call(ctx, http.MethodPost, "/open", nil, nil, nil)
			var refused *refusal
			if errors.As(err, &refused) {
				return nil // without Docker nothing was closed
			}
			return err
		}),
		r.step(ctx, stepCancel, r.cancelCampaign),
	)
}

func (r *run) cancelCampaign(ctx context.Context) error {
	c, err := r.database.read(ctx, r.start.Campaign)
	if err != nil {
		return err
	}
	switch c.status {
	case domain.CampaignQueued:
		return errors.New("the campaign has no recipients yet")
	case domain.CampaignSending:
	default:
		return nil // never launched, or complete
	}
	if err := r.findOwner(ctx); err != nil {
		return err
	}
	for _, channel := range c.channels {
		if channel.Status != domain.ChannelSending {
			continue
		}
		path := fmt.Sprintf("/api/campaigns/%s/channels/%s/cancel", r.start.Campaign, channel.Channel)
		err := r.api.call(ctx, http.MethodPost, path, asVisitor(r.visitor(), ""), struct{}{}, nil)
		if err != nil && !isRefused(err, domain.ErrChannelStateChanged.Code) {
			return err
		}
	}
	return nil
}

func (r *run) lookAtDatabase(ctx context.Context) {
	next, err := r.database.read(ctx, r.start.Campaign)
	if err != nil {
		r.mu.Lock()
		isNew := !r.isBlind
		r.isBlind = true
		r.mu.Unlock()
		if isNew { // once for each outage: Postgres dies during runs on purpose
			r.log.Warn("campaign of the run not readable", obs.Ctx(ctx), zap.Error(err))
		}
		return
	}
	r.mu.Lock()
	r.isBlind = false
	r.campaign = next
	if len(next.channels) > 0 {
		r.numbers = &numbers{ReadAt: next.at, Channels: next.channels}
	}
	r.touch()
	r.mu.Unlock()
	r.tell(ctx, next)
}

// tell turns what a read found into events, each of them once.
func (r *run) tell(ctx context.Context, after snapshot) {
	if after.isReady() && len(r.eventsOf("campaign_ready")) == 0 {
		r.happened(ctx, Event{Source: "postgres", Kind: "campaign_ready"})
	}
	for _, c := range after.channels {
		if c.Status == domain.ChannelSending || c.Status == domain.ChannelCancelling {
			continue
		}
		isKnown := slices.ContainsFunc(r.eventsOf("channel_ended"), func(e Event) bool { return e.Channel == c.Channel })
		if !isKnown {
			r.happened(ctx, Event{Source: "postgres", Kind: "channel_ended", Channel: c.Channel})
		}
	}
}

func (r *run) eventsOf(kind string) (list []Event) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, e := range r.events {
		if e.Kind == kind {
			list = append(list, e)
		}
	}
	return list
}

func (r *run) lookAtProvider(ctx context.Context) {
	var next providerStatus
	if err := r.mock.call(ctx, http.MethodGet, "/admin/plan", nil, nil, &next); err != nil {
		r.log.Debug("provider not readable", obs.Ctx(ctx), zap.Error(err))
		return
	}
	r.mu.Lock()
	r.provider, r.providerAt = &next, time.Now()
	r.mu.Unlock()
}

func (r *run) lookAtGate(ctx context.Context) {
	var next gateStatus
	if err := r.gate.call(ctx, http.MethodGet, "/status", nil, nil, &next); err != nil {
		r.log.Debug("gate not readable", obs.Ctx(ctx), zap.Error(err))
		return
	}
	r.mu.Lock()
	r.containers = &next
	r.touch()
	r.mu.Unlock()
}
