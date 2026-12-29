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
	Fault   string         `json:"fault,omitzero"`
	Reason  string         `json:"reason,omitzero"` // why a channel waits
	Until   *time.Time     `json:"until,omitzero"`
	// Container and Job are what the event happened to.
	Container string `json:"container,omitzero"`
	Job       int64  `json:"job,omitzero"`
}

const (
	sourceRunner   = "runner"
	sourcePostgres = "postgres"
)

// Events that something looks for again.
const (
	eventReady        = "campaign_ready"
	eventWaits        = "channel_waits"
	eventChannelEnded = "channel_ended"
	eventFaultStarted = "fault_started"
	eventFaultEnded   = "fault_ended"
	eventFirstEffect  = "first_effect"
	eventAsked        = "asked"
	eventResumed      = "resumed"
	eventRunEnded     = "run_ended"

	eventCancelled     = "channel_cancelled"
	eventDied          = "service_died"
	eventOpened        = "container_started"
	eventServiceReady  = "service_ready"
	eventInterrupted   = "job_interrupted"
	eventRescued       = "job_rescued"
	eventLeaderChanged = "leader_changed"

	eventAIFailed = "ai_failed" // a person sees the error
	eventRetried  = "retried"
)

// run is one scenario. Everything that has to survive a restart is an entry of its file.
type run struct {
	*Runner
	series *series // nil for a run that was started alone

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
	firstChecks  []firstCheck
	checksAt     time.Time // until when messages without a result were looked for
	closings     []closing
	approvals    []approval
	deaths       []death
	catches      []caught
	unclear      []domain.BatchID
	calls        []aiCall
	begunAt      map[string]time.Time // when a step was noted

	// The rest is known only while this process lives.
	isResumed  bool           // an earlier process began the run
	owner      domain.OwnerID // never stored and never logged
	campaign   snapshot
	isBlind    bool   // the last look at Postgres failed
	leader     string // the worker that leads River
	provider   *providerStatus
	providerAt time.Time
	containers *gateStatus
	waitingFor string
	changed    chan struct{} // closed at the next change
	ownerCame  chan struct{}
	interrupt  context.CancelCauseFunc
	telling    sync.Mutex
	drawing    drawing
}

var errStopRequested = errors.New("scenario: a person stopped the run")

// endError ends a run that cannot go on.
type endError struct{ reason string }

func (e *endError) Error() string { return "scenario: " + e.reason }

func newRun(r *Runner, s start) *run {
	return &run{Runner: r, start: s, begunAt: map[string]time.Time{}, changed: make(chan struct{}), ownerCame: make(chan struct{}, 1)}
}

// apply takes one entry over. The same entries give the same run after a restart.
func (r *run) apply(e entry) {
	switch {
	case e.Start != nil:
		r.start, r.began = *e.Start, e.At
	case e.Todo != "":
		r.todo = append(r.todo, e.Todo)
		r.begunAt[e.Todo] = e.At
	case e.Done != "":
		r.done = append(r.done, e.Done)
	case e.Event != nil:
		r.events = append(r.events, *e.Event)
	case e.Numbers != nil:
		r.numbers = e.Numbers
	case e.Consents != nil:
		r.readConsents(e.Consents)
		r.consentsKept = e.Consents.Through
	case e.Checks != nil:
		r.firstChecks, r.checksAt = append(r.firstChecks, e.Checks.Channels...), e.Checks.Through
	case e.Closings != nil:
		r.closings = append(r.closings, e.Closings...)
	case e.Approvals != nil:
		r.approvals = append(r.approvals, e.Approvals...)
	case e.Deaths != nil:
		r.deaths = append(r.deaths, e.Deaths...)
	case e.Caught != nil:
		r.catches = append(r.catches, *e.Caught)
	case e.Unclear != nil:
		r.unclear = append(r.unclear, *e.Unclear)
	case e.Call != nil:
		r.calls = append(r.calls, *e.Call)
	case e.Audit != nil:
		r.audit = e.Audit
	case e.End != nil:
		r.end, r.endedAt = e.End, e.At
	}
	if e.Zero != nil {
		r.zero, r.boot, r.consentsAt, r.checksAt = *e.Zero, e.Boot, *e.Zero, *e.Zero
	}
}

// touch tells the open screens that something changed. The caller holds the lock.
func (r *run) touch() {
	close(r.changed)
	r.changed = make(chan struct{})
	if r.series != nil {
		r.series.touch()
	}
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
	if e.Fault != "" {
		fields = append(fields, zap.String("fault", e.Fault))
		if i := slices.IndexFunc(r.start.Faults, func(f Fault) bool { return f.ID == e.Fault }); i >= 0 {
			fields = append(fields, zap.String("fault_title", r.start.Faults[i].spec().title))
		}
	}
	if e.Reason != "" {
		fields = append(fields, zap.String("reason", e.Reason))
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
	defer func() {
		if process.Err() == nil {
			r.drawLast(process) // after the watchers, which draw too
		}
	}()
	var watchers sync.WaitGroup
	defer watchers.Wait()
	defer stopWatching()
	for _, look := range []func(context.Context){r.lookAtDatabase, r.lookAtProvider, r.lookAtGate, r.lookAtConsents, r.bringChecksForward, r.lookAtWork, r.draw} {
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
		next.Verdicts, next.Received = r.judged(ctx, next.Reason)
	}
	if errors.Is(context.Cause(ctx), errStopRequested) {
		return ending{Status: stopped}, nil // a stopped run promises nothing
	}
	if ctx.Err() != nil {
		return ending{}, context.Cause(ctx)
	}
	return ending{Status: finished, Reason: next.Reason}, errors.Join(err, r.write(entry{Audit: &next}))
}

func (r *run) judged(ctx context.Context, reason string) ([]verdict, []received) {
	isOfAI := isOfAI(r.start.Faults)
	isJudgeable := reason == "" || reason == endTimeLimit || isOfAI && reason == endCampaignFailed
	if !isJudgeable {
		return nothingTested(r.start.Faults, reason), nil
	}
	r.wait(waitAudit)
	var found *evidence
	if err := r.insist(ctx, func(ctx context.Context) (err error) {
		if isOfAI {
			found, err = r.collectAI(ctx)
		} else {
			found, err = r.collect(ctx)
		}
		return err
	}); err != nil {
		if ctx.Err() == nil {
			r.log.Error("the evidence of a run is not readable", obs.Ctx(ctx), zap.Error(err))
		}
		return nothingTested(r.start.Faults, untestedNoEvidence), nil
	}
	list := judge(found)
	r.happened(ctx, Event{Source: sourceRunner, Kind: "promises_checked"})
	r.logProof(ctx, list)
	return list, found.receivedBy()
}

// logProof writes one line for each group, with the people in it, so that a judgement can be followed from
// the log to the messages of a person.
func (r *run) logProof(ctx context.Context, list []verdict) {
	for _, v := range list {
		log := r.log.With(zap.String("promise", v.Promise), zap.String("fault", v.Fault), zap.String("result", v.Result))
		log.Info("promise judged", obs.Ctx(ctx), zap.String("reason", v.Reason), zap.Int("checked", v.Checked),
			zap.Int("broken", v.Broken), zap.Int("known", v.Known), zap.Int("undecided", v.Undecided))
		for _, g := range v.Groups {
			log.Info("proof of a promise", obs.Ctx(ctx), zap.String("group", g.Name), zap.String("meaning", g.Result),
				zap.Int("count", g.Count), zap.String("delivery_ids", g.ids()))
		}
	}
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
	if len(r.eventsOf(eventRunEnded)) == 0 {
		r.happened(ctx, Event{Source: sourceRunner, Kind: eventRunEnded})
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
	// A series goes on without Docker. The runs that need it are untested then.
	isOpened, _ := r.has(stepOpenCampaign)
	if r.series != nil && !isOpened && needsDocker(r.start.Faults) && !r.hasDocker(ctx) {
		return &endError{errNoDocker.Code}
	}
	r.wait(waitCampaign)
	if err := r.openCampaign(ctx); err != nil {
		return err
	}
	if isOfAI(r.start.Faults) {
		return r.performAI(ctx)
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
	note := entry{}
	if isBegun, _ := r.has(stepOpenCampaign); !isBegun && isOfAI(r.start.Faults) {
		note.Zero = new(time.Now()) // otherwise the launch is the beginning
	}
	return r.stepWith(ctx, stepOpenCampaign, note, func(context.Context) error {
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
		if !isFound && err == nil && r.series != nil {
			owner, isFound, err = r.series.findOwner(ctx)
		}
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
	for began := time.Now(); ; {
		end := began.Add(readyTime)
		if isOfAI(r.start.Faults) {
			end = r.limit()
		}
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
			if isOfAI(r.start.Faults) {
				return &endError{endTimeLimit}
			}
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
	isExpected := slices.ContainsFunc(r.start.Faults, func(f Fault) bool { return f.Kind == aiError || f.Kind == aiSilence })
	return (r.isResumed || isExpected) && g.runs < mostRuns
}

func (r *run) retry(ctx context.Context, g generation) error {
	step := fmt.Sprintf("retry_%s_%d", g.id, g.runs)
	if _, isDone := r.has(step); isDone {
		return nil // what was read is older than the retry
	}
	if isBegun, _ := r.has(step); !isBegun {
		r.happened(ctx, Event{Source: sourcePostgres, Kind: eventAIFailed})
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
		r.happened(ctx, Event{Source: sourceRunner, Kind: eventRetried})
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
		version := r.seen().version
		if slices.ContainsFunc(r.start.Faults, func(f Fault) bool { return f.Kind == approvedAgain }) {
			return r.approveTwice(ctx, version)
		}
		err := r.approve(ctx, version)
		if isRefused(err, domain.ErrAlreadyLaunched.Code) {
			return nil
		}
		return err
	}); err != nil {
		return err
	}
	r.happened(ctx, Event{Source: sourceRunner, Kind: "launched"})
	return nil
}

func (r *run) approve(ctx context.Context, version int64) error {
	return r.api.call(ctx, http.MethodPost, "/api/campaigns/"+r.start.Campaign.String()+"/launch",
		asVisitor(r.visitor(), ""), map[string]int64{"version": version}, nil)
}

// limit is when the run ends at the latest.
func (r *run) limit() time.Time {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.overAt().Add(r.cfg.SettleTime)
}

func (r *run) sendPlan(ctx context.Context) error {
	end := r.limit()
	return r.mock.call(ctx, http.MethodPut, "/admin/plan", nil, providerPlan{
		ID: r.start.Run.String(), EndsAt: end, Faults: providerFaults(r.start.Faults, r.zeroAt(), end),
	}, nil)
}

func (r *run) zeroAt() time.Time {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.zero
}

// follow waits for silence: everybody has a final result and nothing is on its way any more. Faults that
// are due later have nobody left to hit then.
func (r *run) follow(ctx context.Context) error {
	return r.whileMaking(ctx, func() error { return r.untilSilence(ctx) })
}

// whileMaking makes the runner's own faults next to do.
func (r *run) whileMaking(ctx context.Context, do func() error) error {
	making, stopMaking := context.WithCancel(ctx)
	var makers sync.WaitGroup
	defer makers.Wait()
	defer stopMaking()
	for _, f := range r.start.Faults {
		if !f.spec().ofProvider {
			makers.Go(func() { r.makeFault(making, f) })
		}
	}
	return do()
}

func (r *run) untilSilence(ctx context.Context) error {
	for {
		r.mu.Lock()
		c, provider := r.campaign, r.provider
		isCurrent := time.Since(r.providerAt) < 5*readEvery
		isRestarted := provider != nil && provider.BootID != r.boot
		isWhole := r.allBack()
		r.mu.Unlock()
		switch isSent := c.status == domain.CampaignCompleted; {
		case isRestarted:
			return &endError{endProviderRestarted}
		case isSent && c.open == 0 && c.unread == 0 && isCurrent && provider.isSilent() && isWhole && !r.isMaking() && r.isSettled(ctx):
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

// isSettled reads again after the provider fell silent: a result may have arrived since the last look.
func (r *run) isSettled(ctx context.Context) bool {
	c, err := r.database.read(ctx, r.start.Campaign)
	return err == nil && c.open == 0 && c.unread == 0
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
	if after.isReady() && len(r.eventsOf(eventReady)) == 0 {
		r.happened(ctx, Event{Source: sourcePostgres, Kind: eventReady})
	}
	for _, c := range after.channels {
		r.tellWait(ctx, c)
		if c.Status == domain.ChannelSending || c.Status == domain.ChannelCancelling {
			continue
		}
		isKnown := slices.ContainsFunc(r.eventsOf(eventChannelEnded), func(e Event) bool { return e.Channel == c.Channel })
		if !isKnown {
			r.happened(ctx, Event{Source: sourcePostgres, Kind: eventChannelEnded, Channel: c.Channel})
		}
	}
}

// tellWait notes that a channel stands still. A limit of the provider is renewed every second or two, so
// the same reason is written once in a while only.
func (r *run) tellWait(ctx context.Context, c channelNumbers) {
	const often = 15 * time.Second
	if c.Wait == nil {
		return
	}
	for _, e := range slices.Backward(r.eventsOf(eventWaits)) {
		if e.Channel != c.Channel {
			continue
		}
		if e.Reason == string(c.Wait.Reason) && (time.Since(e.At) < often || e.Until.Equal(c.Wait.Until)) {
			return
		}
		break
	}
	r.happened(ctx, Event{
		Source: sourcePostgres, Kind: eventWaits, Channel: c.Channel, Reason: string(c.Wait.Reason), Until: new(c.Wait.Until),
	})
}

// tellFaults turns what the provider reports into events, each of them once.
func (r *run) tellFaults(ctx context.Context, s *providerStatus) {
	if s.Plan == nil || s.Plan.ID != r.start.Run.String() {
		return
	}
	r.telling.Lock() // the watcher and the judgement may both have news
	defer r.telling.Unlock()
	once := func(e Event) {
		isKnown := slices.ContainsFunc(r.eventsOf(e.Kind), func(old Event) bool { return old.Fault == e.Fault && old.Channel == e.Channel })
		if !isKnown {
			e.Source = "provider"
			r.happened(ctx, e)
		}
	}
	zero := r.zeroAt()
	resumed := func(f Fault, channel domain.Channel, over time.Time) {
		if at, isResumed := acceptedAfter(s.Plan.Requests, channel, over); isResumed {
			once(Event{At: at, Kind: eventResumed, Channel: channel, Fault: f.ID})
		}
	}
	for _, f := range r.start.Faults {
		if f.Kind == workerDeath || f.Kind == postgresDeath {
			r.mu.Lock()
			dead := r.deathsOf(f)
			r.mu.Unlock()
			for _, channel := range domain.Channels {
				if len(dead) == 0 || !f.hits(channel) {
					continue
				}
				over := dead[len(dead)-1].At
				if f.Kind == postgresDeath {
					over = dead[0].ReopenAt
				}
				resumed(f, channel, over)
			}
			continue
		}
		i := slices.IndexFunc(s.Plan.Faults, func(known faultFacts) bool { return known.ID == f.ID })
		if i < 0 {
			continue
		}
		facts := s.Plan.Faults[i]
		if facts.StartedAt != nil {
			once(Event{At: *facts.StartedAt, Kind: eventFaultStarted, Channel: f.Channel, Fault: f.ID})
		}
		if facts.FirstEffectAt != nil {
			once(Event{At: *facts.FirstEffectAt, Kind: eventFirstEffect, Channel: f.Channel, Fault: f.ID})
		}
		if facts.EndedAt != nil && f.Seconds > 0 {
			once(Event{At: *facts.EndedAt, Kind: eventFaultEnded, Channel: f.Channel, Fault: f.ID})
		}
		for _, channel := range domain.Channels {
			if !f.spec().blocks || f.Seconds == 0 || !f.hits(channel) || facts.Effects == 0 {
				continue
			}
			resumed(f, channel, f.ends(zero))
		}
	}
	for _, channel := range domain.Channels {
		if i := slices.IndexFunc(s.Plan.Questions, func(q question) bool { return q.Channel == channel }); i >= 0 {
			once(Event{At: s.Plan.Questions[i].At, Kind: eventAsked, Channel: channel})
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
	isJudged := r.audit != nil
	r.mu.Unlock()
	if !isJudged {
		r.tellFaults(ctx, &next)
	}
}

func (r *run) lookAtGate(ctx context.Context) {
	var next gateStatus
	if err := r.gate.call(ctx, http.MethodGet, "/status", nil, nil, &next); err != nil {
		r.log.Debug("gate not readable", obs.Ctx(ctx), zap.Error(err))
		return
	}
	r.mu.Lock()
	r.containers = &next
	isJudged := r.audit != nil
	r.touch()
	r.mu.Unlock()
	if !isJudged {
		r.tellServices(ctx, &next)
	}
}
