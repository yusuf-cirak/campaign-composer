package scenario

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"go.uber.org/zap"

	"smart-campaign-composer/internal/application/composer"
	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/obs"
)

// The two calls that a campaign needs.
const (
	callRule = "rule"
	callText = "text"
)

// What the free AI did with a call. All but the refused ones would have been paid for.
const (
	callAnswered = "answered"
	callRefused  = "refused"
	callSilent   = "silent"
	callBroken   = "broken"
)

// aiCall is one call as the free AI saw it. It is written down before anything is answered, so a call that
// nobody recorded has cost nothing.
type aiCall struct {
	At      time.Time `json:"at"`
	Kind    string    `json:"kind"`
	Outcome string    `json:"outcome"`
}

func (c aiCall) isPaid() bool { return c.Outcome != callRefused }

// ServeAI is the free AI of the runs. It speaks Claude's streaming format, so the worker talks to it with
// the client of the live mode.
func (r *Runner) ServeAI(ctx context.Context) error {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/messages", r.answerAI)
	return serve(ctx, r.cfg.AIAddr, mux)
}

func (r *Runner) answerAI(w http.ResponseWriter, request *http.Request) {
	const maxBody = 1 << 20
	raw, err := io.ReadAll(http.MaxBytesReader(w, request.Body, maxBody))
	if err != nil {
		return
	}
	call := aiCall{Kind: callText, Outcome: callAnswered}
	if strings.Contains(string(raw), "is_campaign") { // the schema that the call asks for
		call.Kind = callRule
	}
	half := func() {}
	all := r.all()
	if i := slices.IndexFunc(all, func(known *run) bool { return !known.isOver() }); i >= 0 {
		if half, err = all[i].receive(context.WithoutCancel(request.Context()), &call); err != nil {
			r.log.Error("call of the ai not stored", zap.Error(err))
			http.Error(w, "no answer", http.StatusInternalServerError)
			return
		}
	}
	const pace = 40 * time.Millisecond // the screen shows the text while it grows
	switch call.Outcome {
	case callRefused:
		w.Header().Set("Content-Type", "application/json")
		const overloaded = 529
		w.WriteHeader(overloaded)
		_, _ = io.WriteString(w, `{"type":"error","error":{"type":"overloaded_error","message":"Overloaded"}}`)
	case callSilent:
		<-request.Context().Done()
	default:
		text, err := scenarioAnswer(call)
		if err != nil {
			http.Error(w, "no answer", http.StatusInternalServerError)
			return
		}
		_ = streamClaude(request.Context(), w, text, pace, half)
	}
}

// receive decides what happens to a call and writes it down. half is called when half of the text is out.
func (r *run) receive(ctx context.Context, call *aiCall) (half func(), err error) {
	r.mu.Lock()
	seen := 0
	for _, known := range r.calls {
		if known.Kind == call.Kind {
			seen++
		}
	}
	r.mu.Unlock()
	half = func() {}
	hit := Fault{}
	for _, f := range r.start.Faults {
		switch {
		case f.Kind == aiError && call.Kind == callText && seen < 2: // the application repeats a refused call once
			call.Outcome = callRefused
		case f.Kind == aiSilence && call.Kind == callText && seen == 0:
			call.Outcome = callSilent
		case f.Kind == aiBroken && call.Kind == callRule && seen == 0:
			call.Outcome = callBroken
		case f.Kind == aiWorkerDeath && call.Kind == callText && seen == 0:
			half = func() { r.killWriter(ctx, f) }
		default:
			continue
		}
		hit = f
	}
	call.At = time.Now()
	if err := r.write(entry{Call: call}); err != nil {
		return nil, err
	}
	if hit.ID != "" && seen == 0 {
		r.happened(ctx, Event{Source: sourceRunner, Kind: eventFaultStarted, Fault: hit.ID})
	}
	return half, nil
}

// killWriter kills the worker that is receiving the text. The text waits meanwhile.
func (r *run) killWriter(ctx context.Context, f Fault) {
	const patience = 20 * time.Second
	ctx, cancel := context.WithTimeout(ctx, patience)
	defer cancel()
	_, worker, err := r.database.jobOf(ctx, r.start.Campaign, f)
	if err == nil {
		err = r.strike(ctx, f, worker)
	}
	if err != nil {
		r.log.Error("the writing worker was not killed", obs.Ctx(ctx), zap.String("fault", f.ID), zap.Error(err))
	}
}

func scenarioAnswer(call aiCall) (string, error) {
	var answer any = composer.ContentAnswer{SMSText: &composer.Scenario.SMS, Email: &composer.Scenario.Email}
	if call.Kind == callRule {
		rule := composer.Scenario.Answer
		if call.Outcome == callBroken {
			rule.Channels = []domain.Channel{"fax"}
		}
		answer = rule
	}
	raw, err := json.Marshal(answer)
	return string(raw), err
}

// streamClaude writes one finished message.
func streamClaude(ctx context.Context, w http.ResponseWriter, text string, pace time.Duration, half func()) error {
	w.Header().Set("Content-Type", "text/event-stream")
	stream := http.NewResponseController(w)
	event := func(name, data string) error {
		if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, data); err != nil {
			return err
		}
		return stream.Flush()
	}
	const (
		open = `{"type":"message_start","message":{"id":"msg_scenario","type":"message","role":"assistant",` +
			`"model":"scenario","content":[],"stop_reason":null,"usage":{"input_tokens":1000,"output_tokens":1}}}`
		block = `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`
		ended = `{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":200}}`
	)
	if err := event("message_start", open); err != nil {
		return err
	}
	if err := event("content_block_start", block); err != nil {
		return err
	}
	const size = 20
	letters := []rune(text)
	middle := len(letters) / 2 / size
	for i := 0; len(letters) > 0; i++ {
		if i == middle {
			half()
		}
		n := min(size, len(letters))
		piece, err := json.Marshal(string(letters[:n]))
		if err != nil {
			return err
		}
		letters = letters[n:]
		data := `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":` + string(piece) + `}}`
		if err := event("content_block_delta", data); err != nil {
			return err
		}
		if err := pause(ctx, pace); err != nil {
			return err
		}
	}
	if err := event("content_block_stop", `{"type":"content_block_stop","index":0}`); err != nil {
		return err
	}
	if err := event("message_delta", ended); err != nil {
		return err
	}
	return event("message_stop", `{"type":"message_stop"}`)
}

// Promises of a run whose faults are the AI's. Such a run sends nothing.
const (
	promiseReady         = "campaign_ready"
	promiseNoNeedless    = "no_needless_paid_call"
	promiseErrorShown    = "error_shown"
	promiseNotByItself   = "not_repeated_by_itself"
	promiseRetryWorks    = "retry_completes"
	promiseCorrectedOnce = "corrected_once"
	promiseWritingAgain  = "writing_restarts"
)

var aiCatalog = []promise{
	{promiseReady, becomesReady},
	{promiseNoNeedless, noNeedlessCall},
}

// isOfAI tells whether a run with these faults ends when its campaign is ready.
func isOfAI(faults []Fault) bool {
	return slices.ContainsFunc(faults, func(f Fault) bool { return f.spec().ofAI })
}

func becomesReady(e *evidence) (p proof, reason string) {
	name := "ready"
	if e.status != domain.CampaignReady || !e.isWritten {
		name = "not_ready"
	}
	i := item{Status: string(e.status)}
	if !e.failedAt.IsZero() {
		i.Steps = append(i.Steps, step{At: e.failedAt, Kind: stepError})
	}
	for _, at := range e.retriedAt {
		i.Steps = append(i.Steps, step{At: at, Kind: stepRetried})
	}
	p.found(name, i)
	return p, ""
}

// noNeedlessCall counts the calls that would have been paid for. The witness is the free AI, not the
// application's own counters.
func noNeedlessCall(e *evidence) (p proof, reason string) {
	for _, kind := range []string{callRule, callText} {
		paid := e.paidCalls(kind)
		isComplete := slices.ContainsFunc(paid, func(c aiCall) bool { return c.Outcome == callAnswered })
		if e.isWritten && !isComplete {
			reason = untestedNoEvidence // an answer that the record does not know
		}
		for i, c := range paid {
			name := "needed_call"
			// One call, and at most one more after a crash or a broken answer. A person may ask again.
			if i >= 2+len(e.retriedAt) || i > 0 && paid[i-1].Outcome == callAnswered && !e.wasDisturbed(paid[i-1].At, c.At) {
				name = "needless_call"
			}
			p.found(name, callItem(c))
		}
	}
	return p, reason
}

func callItem(calls ...aiCall) (i item) {
	for _, c := range calls {
		i.Steps = append(i.Steps, step{At: c.At, Kind: stepCall, Detail: c.Outcome, Code: c.Kind})
	}
	return i
}

func (e *evidence) paidCalls(kind string) (list []aiCall) {
	for _, c := range e.calls {
		if c.Kind == kind && c.isPaid() {
			list = append(list, c)
		}
	}
	return list
}

// wasDisturbed: an answer may get lost with a service that died, or with a runner, whose AI dies with it.
func (e *evidence) wasDisturbed(from, to time.Time) bool {
	return slices.ContainsFunc(e.deaths, func(d death) bool { return d.At.After(from) && d.At.Before(to) }) ||
		slices.ContainsFunc(e.retriedAt, func(at time.Time) bool { return at.After(from) && at.Before(to) })
}

// callsHit are the text calls that a fault spoiled.
func (e *evidence) callsHit(f Fault) (list []aiCall) {
	outcome := map[string]string{aiError: callRefused, aiSilence: callSilent, aiBroken: callBroken}[f.Kind]
	for _, c := range e.calls {
		if c.Outcome == outcome {
			list = append(list, c)
		}
	}
	return list
}

// errorLimit is how long the application waits for the AI.
const errorLimit = 105 * time.Second

// errorShown: the person sees in time that the AI does not answer.
func errorShown(e *evidence, f Fault) (p proof, reason string) {
	const reading = 5 * time.Second // the application saves it, and the runner looks once a second
	hit := e.callsHit(f)
	if len(hit) == 0 {
		return p, untestedNoEffect
	}
	p.LimitMS = errorLimit.Milliseconds()
	i := callItem(hit...)
	if e.failedAt.IsZero() {
		p.found("error_never", i)
		return p, ""
	}
	took, name := e.failedAt.Sub(e.lastObstacle(hit[0].At, e.failedAt)), "error_in_time"
	if took > errorLimit+reading {
		name = "error_late"
	}
	p.TookMS, i.TookMS = took.Milliseconds(), took.Milliseconds()
	i.Steps = append(i.Steps, step{At: e.failedAt, Kind: stepError})
	p.found(name, i)
	// A call that was refused at once may be repeated for free, and only once.
	if f.Kind == aiError && len(hit) != 2 {
		p.found("wrong_repeats", callItem(hit...))
	}
	return p, ""
}

// notByItself: a call that hangs may have been paid, so only a person may repeat it.
func notByItself(e *evidence, f Fault) (p proof, reason string) {
	hit := e.callsHit(f)
	if len(hit) == 0 {
		return p, untestedNoEffect
	}
	for _, c := range e.calls {
		if c.Kind == callText && c.At.After(hit[0].At) && !e.wasDisturbed(hit[0].At, c.At) {
			p.found("repeated_by_itself", callItem(c))
		}
	}
	if len(p.Groups) == 0 {
		p.found("not_repeated", callItem(hit...))
	}
	return p, ""
}

func retryCompletes(e *evidence, f Fault) (p proof, reason string) {
	switch {
	case len(e.callsHit(f)) == 0:
		return p, untestedNoEffect
	case len(e.retriedAt) == 0:
		return p, untestedNoEvidence // no error, so nobody asked again
	}
	return becomesReady(e)
}

func correctedOnce(e *evidence, f Fault) (p proof, reason string) {
	hit := e.callsHit(f)
	if len(hit) == 0 {
		return p, untestedNoEffect
	}
	paid := e.paidCalls(callRule)
	name := "corrected"
	if len(paid) != 2 || paid[1].Outcome != callAnswered || !e.failedAt.IsZero() {
		name = "not_corrected"
	}
	p.found(name, callItem(paid...))
	return p, ""
}

func writingRestarts(e *evidence, f Fault) (p proof, reason string) {
	const longest = 3 * time.Minute
	dead := e.deathsOf(f)
	if len(dead) == 0 {
		return p, untestedNoEffect
	}
	p.LimitMS, p.IsLeaderDead = longest.Milliseconds(), dead[0].IsLeader
	died := step{At: dead[0].At, Kind: stepDied, Detail: dead[0].Service}
	for _, c := range e.calls {
		if c.Kind == callText && c.At.After(dead[0].At) {
			i, name := callItem(c), "in_time"
			i.TookMS = c.At.Sub(e.lastObstacle(dead[0].At, c.At)).Milliseconds()
			i.Steps = slices.Insert(i.Steps, 0, died)
			if i.TookMS > p.LimitMS {
				name = "too_late"
			}
			p.TookMS = i.TookMS
			p.found(name, i)
			return p, ""
		}
	}
	p.found("never_again", item{Steps: []step{died}})
	return p, ""
}

// collectAI reads what a run without messages is judged by.
func (r *run) collectAI(ctx context.Context) (*evidence, error) {
	c, err := r.database.read(ctx, r.start.Campaign)
	if err != nil {
		return nil, err
	}
	e := &evidence{status: c.status, isWritten: c.isReady(), facts: map[string]faultFacts{}}
	r.mu.Lock()
	defer r.mu.Unlock()
	e.faults, e.zero, e.lastEnd = r.start.Faults, r.zero, r.overAt()
	e.deaths, e.calls = slices.Clone(r.deaths), slices.Clone(r.calls)
	for _, event := range r.events {
		switch event.Kind {
		case eventAIFailed:
			e.failedAt = cmp.Or(e.failedAt, event.At)
		case eventRetried:
			e.retriedAt = append(e.retriedAt, event.At)
		}
	}
	return e, nil
}

// performAI prepares the campaign and stops there.
func (r *run) performAI(ctx context.Context) error {
	return r.whileMaking(ctx, func() error {
		if err := r.untilReady(ctx); err != nil {
			return err
		}
		for {
			r.mu.Lock()
			isWhole := r.allBack()
			r.mu.Unlock()
			switch {
			case isWhole && !r.isMaking():
				return nil
			case time.Now().After(r.limit()):
				return &endError{endTimeLimit}
			}
			if err := r.nextChange(ctx); err != nil {
				return err
			}
		}
	})
}

// finishKilling ends a kill that the last runner began.
func (r *run) finishKilling(ctx context.Context, f Fault) error {
	if isBegun, isDone := r.has(faultStep(f)); isBegun && !isDone {
		err := r.strike(ctx, f, "")
		var early *endError
		if errors.As(err, &early) {
			return r.write(entry{Done: faultStep(f)})
		}
		return err
	}
	return nil
}
