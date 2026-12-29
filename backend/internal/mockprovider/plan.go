package mockprovider

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"
)

// The faults a plan may hold.
const (
	// These answer a request. Those active at the same time take turns.
	rateLimited     = "rate_limited"
	unavailable     = "unavailable"
	serverError     = "server_error"
	unauthorized    = "unauthorized"
	unclearRefusal  = "unclear_refusal"
	refusedCampaign = "refused_campaign"
	refusedPeople   = "refused_people"
	noReply         = "no_reply"        // accepts and never answers
	connectionLost  = "connection_lost" // accepts and hangs up without an answer
	tooLate         = "too_late"        // accepts long after the caller left

	// These keep one request waiting until it is released.
	holdBefore = "hold_before_accept"
	holdAfter  = "hold_after_accept"

	unreachable = "unreachable"

	// These decide what happens to people.
	refusedText  = "refused_text"
	unknownError = "unknown_error" // for one whole batch
	phoneOff     = "phone_off"     // every second person is reached at the next attempt
	landline     = "landline"
	stopReply    = "stop"
	spam         = "spam"

	// These decide how results travel.
	webhookLate      = "webhook_late"
	webhookDuplicate = "webhook_duplicate"
	webhookShuffled  = "webhook_shuffled"
	webhookLost      = "webhook_lost"
)

// lateFactor is how much longer a late webhook takes than a usual one.
const lateFactor = 15

var answerFaults = []string{
	rateLimited, unavailable, serverError, unauthorized, unclearRefusal, refusedCampaign, refusedPeople, noReply, connectionLost, tooLate,
}

// personFaults hit a fixed number of people, in this order.
var personFaults = []struct {
	kind     string
	people   int
	outcomes []outcome
}{
	{phoneOff, 100, []outcome{{undelivered, "30003"}}},
	{landline, 10, []outcome{{undelivered, "30006"}}},
	{stopReply, 10, []outcome{{failed, "21610"}}},
	{spam, 10, []outcome{{delivered, ""}, {spamReport, ""}}},
}

const mostRefusedPeople = 10

var bothChannels = []string{"sms", "email"}

// faultChannels lists where a fault may happen. The channels share one address, so nobody can reach
// either of them during "unreachable", and it names no channel.
var faultChannels = map[string][]string{
	rateLimited: bothChannels, unavailable: bothChannels, serverError: bothChannels, unauthorized: bothChannels,
	unclearRefusal: bothChannels, refusedCampaign: bothChannels, refusedPeople: bothChannels, noReply: bothChannels,
	connectionLost: bothChannels, tooLate: bothChannels, holdBefore: bothChannels, holdAfter: bothChannels, unreachable: {""},
	refusedText: bothChannels, unknownError: bothChannels, phoneOff: {"sms"}, landline: {"sms"}, stopReply: {"sms"},
	spam: {"email"}, webhookLate: bothChannels, webhookDuplicate: bothChannels, webhookShuffled: {"email"},
	webhookLost: bothChannels,
}

type planRequest struct {
	ID     string         `json:"id"`
	EndsAt time.Time      `json:"ends_at"`
	Faults []faultRequest `json:"faults"`
}

type faultRequest struct {
	ID       string    `json:"id"`
	Channel  string    `json:"channel,omitzero"`
	Kind     string    `json:"kind"`
	StartsAt time.Time `json:"starts_at"`
	EndsAt   time.Time `json:"ends_at"`
}

func (r planRequest) check() error {
	if r.ID == "" || r.EndsAt.IsZero() {
		return errors.New("a plan needs an id and an end")
	}
	seen := map[string]bool{}
	for _, f := range r.Faults {
		channels, isKnown := faultChannels[f.Kind]
		switch {
		case f.ID == "" || seen[f.ID]:
			return errors.New("every fault needs its own id")
		case !isKnown:
			return fmt.Errorf("fault %s: unknown kind", f.ID)
		case !slices.Contains(channels, f.Channel):
			return fmt.Errorf("fault %s: not possible on this channel", f.ID)
		case f.StartsAt.IsZero() || !f.StartsAt.Before(f.EndsAt) || f.EndsAt.After(r.EndsAt):
			return fmt.Errorf("fault %s: must start before it ends, and end with the plan at the latest", f.ID)
		}
		seen[f.ID] = true
	}
	return nil
}

// States of a held request.
const (
	holdWaiting  = "waiting"
	holdReleased = "released"
	holdDropped  = "dropped" // the caller left
	holdExpired  = "expired"
)

type fault struct {
	faultRequest
	firstEffect time.Time
	effects     int
	hit         []string // delivery ids of the people it hit

	// Only of a held request.
	batch   string
	hold    string
	caller  context.Context //nolint:containedctx // tells whether the caller still waits
	release chan struct{}
}

func (f *fault) isActive(now time.Time) bool { return !now.Before(f.StartsAt) && now.Before(f.EndsAt) }

// note records that the fault did something.
func (f *fault) note(now time.Time) {
	if f.effects == 0 {
		f.firstEffect = now
	}
	f.effects++
}

// personFault is what a person has. Nobody gets a second one.
type personFault struct {
	outcomes []outcome
	recovers bool // at the next attempt
}

type lateRequest struct {
	channel string
	request sendRequest
	taken   chan struct{}
}

type question struct {
	Channel string    `json:"channel"`
	BatchID string    `json:"batch_id"`
	At      time.Time `json:"at"`
	Found   int       `json:"found"`
}

// plan is the behavior of both channels during one scenario run. It never calls a channel, whose lock
// may be held while it is asked.
type plan struct {
	id     string
	endsAt time.Time
	// over ends with the plan: at its last hour, when it is deleted or when the process stops.
	over context.Context //nolint:containedctx // belongs to the plan, not to a request
	end  context.CancelFunc

	mu        sync.Mutex
	stoppedAt time.Time // set when the plan was deleted
	faults    []*fault
	turns     map[string]int
	people    map[string]*personFault // by channel and address
	late      []*lateRequest
	requests  []arrival
	questions []question
}

func newPlan(ctx context.Context, r planRequest) *plan {
	p := &plan{id: r.ID, endsAt: r.EndsAt, turns: map[string]int{}, people: map[string]*personFault{}}
	p.over, p.end = context.WithDeadline(ctx, r.EndsAt)
	for _, f := range r.Faults {
		p.faults = append(p.faults, &fault{faultRequest: f, release: make(chan struct{})})
	}
	return p
}

func (p *plan) stop() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.stoppedAt.IsZero() && p.over.Err() == nil {
		p.stoppedAt = time.Now()
		p.end()
	}
}

func (p *plan) isRunning(now time.Time) bool { return p.over.Err() == nil && now.Before(p.endsAt) }

// active returns the running faults of these kinds on the channel, in the order of the plan.
func (p *plan) active(channel string, now time.Time, kinds ...string) (list []*fault) {
	if !p.isRunning(now) {
		return nil
	}
	for _, f := range p.faults {
		if f.Channel == channel && f.isActive(now) && slices.Contains(kinds, f.Kind) {
			list = append(list, f)
		}
	}
	return list
}

func (p *plan) isUnreachable(now time.Time) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	list := p.active("", now, unreachable)
	for _, f := range list {
		if f.effects == 0 {
			f.note(now)
		}
	}
	return len(list) > 0
}

// nextAnswer returns the kind of fault that answers this request, or "". A request that is to be held
// meets no other fault. refused holds the positions of refusedPeople.
func (p *plan) nextAnswer(channel string, to []recipient, now time.Time) (kind string, refused []int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.unusedHold(channel, now) != nil {
		return "", nil
	}
	list := p.active(channel, now, answerFaults...)
	for range list {
		f := list[p.turns[channel]%len(list)]
		p.turns[channel]++
		if f.Kind == refusedPeople {
			if refused = p.refuse(f, channel, to); len(refused) == 0 {
				continue // it hit everybody it may
			}
		}
		f.note(now)
		return f.Kind, refused
	}
	return "", nil
}

func (p *plan) refuse(f *fault, channel string, to []recipient) (positions []int) {
	for i, person := range to {
		key := channel + person.Address
		if len(f.hit) == mostRefusedPeople {
			break
		}
		if p.people[key] != nil {
			continue
		}
		p.people[key] = &personFault{outcomes: []outcome{{delivered, ""}}}
		f.hit = append(f.hit, person.Tags["delivery_id"])
		positions = append(positions, i)
	}
	return positions
}

func (p *plan) unusedHold(channel string, now time.Time) *fault {
	for _, f := range p.active(channel, now, holdBefore, holdAfter) {
		if f.hold == "" {
			return f
		}
	}
	return nil
}

// startHold takes the fault that holds this request, if there is one.
func (p *plan) startHold(caller context.Context, channel, batch string, now time.Time) *fault {
	p.mu.Lock()
	defer p.mu.Unlock()
	f := p.unusedHold(channel, now)
	if f != nil {
		f.note(now)
		f.batch, f.hold, f.caller = batch, holdWaiting, caller
	}
	return f
}

// waitHold returns how the wait ended. The state is decided under the lock, so a release that was
// confirmed always counts.
func (p *plan) waitHold(f *fault) string {
	end := holdExpired
	select {
	case <-f.release:
	case <-f.caller.Done():
		end = holdDropped
	case <-time.After(time.Until(f.EndsAt)):
	case <-p.over.Done():
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if f.hold == holdWaiting {
		f.hold = end
	}
	return f.hold
}

// releaseHold reports false when the request does not wait any more.
func (p *plan) releaseHold(id string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, f := range p.faults {
		if f.ID == id && f.hold == holdWaiting && f.caller.Err() == nil {
			f.hold = holdReleased
			close(f.release)
			return true
		}
	}
	return false
}

// keepLate stores a request that is accepted later. It returns when that must happen at the latest.
func (p *plan) keepLate(channel string, request sendRequest, now time.Time) (*lateRequest, time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	end := now
	for _, f := range p.active(channel, now, tooLate) {
		end = f.EndsAt
	}
	l := &lateRequest{channel: channel, request: request, taken: make(chan struct{})}
	p.late = append(p.late, l)
	return l, end
}

// takeLate removes and returns the stored requests that hold one of these people.
func (p *plan) takeLate(channel string, to []recipient) (taken []sendRequest) {
	ids := map[string]bool{}
	for _, person := range to {
		ids[person.Tags["delivery_id"]] = true
	}
	return p.removeLate(func(l *lateRequest) bool {
		return l.channel == channel && slices.ContainsFunc(l.request.To, func(r recipient) bool { return ids[r.Tags["delivery_id"]] })
	})
}

func (p *plan) removeLate(is func(*lateRequest) bool) (taken []sendRequest) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.late = slices.DeleteFunc(p.late, func(l *lateRequest) bool {
		if !is(l) {
			return false
		}
		close(l.taken)
		taken = append(taken, l.request)
		return true
	})
	return taken
}

// fates decides what happens to the accepted people of one request. isUnknown marks the batch of "unknown_error".
func (p *plan) fates(channel string, to []recipient, now time.Time) (fates [][]outcome, isUnknown bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	fates = make([][]outcome, len(to))
	if list := p.active(channel, now, refusedText); len(list) > 0 {
		list[0].note(now)
		return everybody(fates, map[string]string{"sms": "30007", "email": "5.7.1"}[channel]), false
	}
	isUntouched := !slices.ContainsFunc(to, func(r recipient) bool { return p.people[channel+r.Address] != nil })
	for _, f := range p.active(channel, now, unknownError) {
		if f.effects > 0 || !isUntouched {
			continue
		}
		f.note(now)
		for _, person := range to {
			p.people[channel+person.Address] = &personFault{outcomes: []outcome{{delivered, ""}}}
		}
		return everybody(fates, map[string]string{"sms": "39999", "email": "5.9.9"}[channel]), true
	}
	shuffled := p.active(channel, now, webhookShuffled)
	for i, person := range to {
		fates[i] = p.fate(channel, person, now)
		if len(shuffled) > 0 && len(fates[i]) == 1 && fates[i][0].status == delivered {
			fates[i] = []outcome{{deferred, "4.2.1"}, {delivered, ""}} // one result has no order to lose
		}
	}
	return fates, false
}

func everybody(fates [][]outcome, code string) [][]outcome {
	for i := range fates {
		fates[i] = []outcome{{undelivered, code}}
	}
	return fates
}

func (p *plan) fate(channel string, person recipient, now time.Time) []outcome {
	key := channel + person.Address
	if has := p.people[key]; has != nil {
		if has.recovers {
			return []outcome{{delivered, ""}}
		}
		return has.outcomes
	}
	for _, kind := range personFaults {
		for _, f := range p.active(channel, now, kind.kind) {
			if len(f.hit) == kind.people {
				continue
			}
			f.note(now)
			p.people[key] = &personFault{outcomes: kind.outcomes, recovers: kind.kind == phoneOff && len(f.hit)%2 == 0}
			f.hit = append(f.hit, person.Tags["delivery_id"])
			return kind.outcomes
		}
	}
	return []outcome{{delivered, ""}}
}

// travel decides how the results of one request travel.
func (p *plan) travel(channel string, delay time.Duration, now time.Time) webhookPlan {
	p.mu.Lock()
	defer p.mu.Unlock()
	w := webhookPlan{DelayMS: int(delay / time.Millisecond)}
	for _, f := range p.active(channel, now, webhookLate, webhookDuplicate, webhookShuffled, webhookLost) {
		f.note(now)
		switch f.Kind {
		case webhookLate:
			w.DelayMS *= lateFactor
		case webhookDuplicate:
			w.Duplicate = true
		case webhookShuffled:
			w.Shuffle = true
		case webhookLost:
			w.Drop = true
		}
	}
	return w
}

func (p *plan) asked(channel, batch string, found int, now time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.questions = append(p.questions, question{Channel: channel, BatchID: batch, At: now, Found: found})
}

// arrival is a request to send that reached the provider while the plan ran.
type arrival struct {
	Channel string    `json:"channel"`
	BatchID string    `json:"batch_id"`
	At      time.Time `json:"at"`
	// Answer is "accepted", "held" or the kind of fault that answered.
	Answer string `json:"answer"`
	// RetryAt is when the caller may come back after "rate_limited".
	RetryAt *time.Time `json:"retry_at"`
	// RetryAfter is the header as it was sent: seconds or a date.
	RetryAfter string `json:"retry_after,omitzero"`
	// Count is how many people the request is for.
	Count int `json:"count"`
	// IsTooFast: it was refused because of the limit of a second, not by the plan.
	IsTooFast bool `json:"is_too_fast,omitzero"`
}

const (
	answerAccepted = "accepted"
	answerHeld     = "held"
)

func (p *plan) arrived(a arrival) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.requests = append(p.requests, a)
}

type planStatus struct {
	ID              string        `json:"id"`
	EndsAt          time.Time     `json:"ends_at"`
	IsRunning       bool          `json:"is_running"`
	Faults          []faultStatus `json:"faults"`
	Requests        []arrival     `json:"requests"`
	Questions       []question    `json:"questions"`
	WaitingRequests int           `json:"waiting_requests"` // held, or to be accepted late
}

type faultStatus struct {
	ID            string     `json:"id"`
	Channel       string     `json:"channel"`
	Kind          string     `json:"kind"`
	StartedAt     *time.Time `json:"started_at"`
	EndedAt       *time.Time `json:"ended_at"`
	FirstEffectAt *time.Time `json:"first_effect_at"`
	Effects       int        `json:"effects"`
	People        []string   `json:"people"`   // delivery ids of those it hit, if it hits people one by one
	BatchID       string     `json:"batch_id"` // of the held request
	Hold          string     `json:"hold"`
}

func (p *plan) status(now time.Time) *planStatus {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := &planStatus{
		ID: p.id, EndsAt: p.endsAt, IsRunning: p.isRunning(now), Faults: []faultStatus{},
		Requests: append([]arrival{}, p.requests...), Questions: append([]question{}, p.questions...),
		WaitingRequests: len(p.late),
	}
	// A deleted plan ends the faults that ran and never starts the others.
	reached := now
	if !p.stoppedAt.IsZero() {
		reached = p.stoppedAt
	}
	for _, f := range p.faults {
		one := faultStatus{
			ID: f.ID, Channel: f.Channel, Kind: f.Kind, Effects: f.effects,
			People: append([]string{}, f.hit...), BatchID: f.batch, Hold: f.hold,
		}
		if !reached.Before(f.StartsAt) {
			one.StartedAt = &f.StartsAt
			switch {
			case !reached.Before(f.EndsAt):
				one.EndedAt = &f.EndsAt
			case !p.stoppedAt.IsZero():
				one.EndedAt = &p.stoppedAt
			}
		}
		if f.effects > 0 {
			one.FirstEffectAt = &f.firstEffect
		}
		if f.hold == holdWaiting {
			s.WaitingRequests++
		}
		s.Faults = append(s.Faults, one)
	}
	return s
}
