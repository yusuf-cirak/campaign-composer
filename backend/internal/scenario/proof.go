package scenario

import (
	"slices"
	"strings"
	"time"

	"smart-campaign-composer/internal/domain"
)

// proof is what a judgement rests on. Everything that was looked at lies in one of the groups, and the
// numbers are added up from them, so the list that a person reads cannot say something else.
type proof struct {
	Checked   int   `json:"checked"`
	Broken    int   `json:"broken"`
	Undecided int   `json:"undecided"` // may have happened before or after the last check
	Known     int   `json:"known"`     // people within a known limit
	TookMS    int64 `json:"took_ms,omitzero"`
	LimitMS   int64 `json:"limit_ms,omitzero"`
	PlannedMS int64 `json:"planned_ms,omitzero"` // what the application would have waited
	// IsLeaderDead: one of the dead workers led River, which finds the lost jobs.
	IsLeaderDead bool    `json:"is_leader_dead,omitzero"`
	Groups       []group `json:"groups"`
}

// group holds everything that came out the same way.
type group struct {
	Name string `json:"name"`
	// Result is what the group means for the promise; empty when it is only told.
	Result string `json:"result"`
	Count  int    `json:"count"`
	// Items are the first ones. People are listed only when something went wrong for them.
	Items []item `json:"items"`
}

// item is one person, request, channel or number. A person is only a delivery id.
type item struct {
	Delivery domain.DeliveryID `json:"delivery,omitzero"`
	Batch    domain.BatchID    `json:"batch,omitzero"`
	Channel  domain.Channel    `json:"channel,omitzero"`
	Status   string            `json:"status,omitzero"`
	Reason   string            `json:"reason,omitzero"`
	Name     string            `json:"name,omitzero"`   // of a number
	Values   []int64           `json:"values,omitzero"` // that were compared
	TookMS   int64             `json:"took_ms,omitzero"`
	Steps    []step            `json:"steps,omitzero"`
}

// step is something that happened to an item.
type step struct {
	At     time.Time `json:"at"`
	Kind   string    `json:"kind"`
	Detail string    `json:"detail,omitzero"`
	Code   string    `json:"code,omitzero"`
}

const (
	stepAccepted  = "accepted"  // by the provider, with the result that it sent
	stepRequested = "requested" // with what the provider did
	stepAsked     = "asked"     // what became of a request
	stepClosed    = "consent_closed"
	stepOpened    = "consent_opened"
	stepAllowed   = "allowed_again"
	stepOver      = "obstacle_over"
	stepSentAgain = "sent_again"
	stepWaits     = "waits"
	stepDied      = "died"
	stepCall      = "ai_call"
	stepError     = "error_shown"
	stepRetried   = "retried"
	stepApproved  = "approved"
)

const (
	undecided = "undecided"
	told      = ""
)

type outcome struct{ name, result string }

// outcomes are the groups of each promise, in the order in which they are shown.
var outcomes = map[string][]outcome{
	promiseNobodyLost: {
		{"lost", broken}, {"stranger", broken}, {"target_differs", broken},
		{"delivered", kept}, {"failed", kept}, {"skipped", kept}, {"judged_elsewhere", told},
	},
	promiseNoSecond: {{"needless_second", broken}, {"one_message", kept}, {"allowed_repeat", kept}, {"judged_elsewhere", told}},
	promiseNumbers: {
		{"rows_differ", broken}, {"screen_differs", broken}, {"rows_match", kept}, {"screen_matches", kept},
	},
	promiseConsent: {
		{"closed_before", broken}, {"consent_open", kept}, {"stopped_by_consent", kept}, {"closed_on_the_way", undecided},
	},
	promiseCompletes: {{"completed", kept}, {"not_completed", broken}},
	promiseSpeed:     {{"over_limit", broken}, {"within_limit", kept}, {"refused_for_speed", told}},

	promiseNobodyFailed: {
		{"gave_up", broken}, {"delivered", kept}, {"failed", kept}, {"skipped", kept}, {"no_result", kept}, {"refused_by_plan", told},
	},
	promiseWaitsAsAsked:  {{"too_early", broken}, {"waited_seconds", kept}, {"waited_until_date", kept}},
	promiseResumes:       goingOn,
	promiseGoesOn:        goingOn,
	promiseWaitsOpenly:   {{"cancelled", broken}, {"silent", broken}, {"not_cancelled", kept}, {"reason_shown", kept}},
	promiseFoundByAsking: {{"not_found", broken}, {"found_by_asking", kept}},
	promiseMissedFound:   {{"not_found", broken}, {"found_by_asking", kept}},
	promiseResultsFound: {
		{"not_found", broken}, {"planned_wrong", broken}, {"found_by_asking", kept}, {"planned_right", kept},
	},
	promiseAtMostThree: {
		{"one_message", kept}, {"two_messages", knownLimit}, {"three_messages", knownLimit}, {"more_messages", broken},
		{"no_result", broken}, {"wrong_result", knownLimit}, {"not_hit", told},
	},
	promiseOnlyTheyFail: {{"refused_not_failed", broken}, {"refused_and_failed", kept}, {"not_hit", told}},
	promiseOnlyThisChannel: {
		{"cancelled_wrong", broken}, {"stopped_too", broken}, {"cancelled_right", kept}, {"went_on", kept},
	},
	promiseSpacedRetries: {
		{"retried_early", broken}, {"fourth_repeat", broken}, {"others_waited", broken},
		{"reached_on_retry", kept}, {"not_reached", kept}, {"one_try", kept},
	},
	promiseNotRepeated:   {{"tried_again", broken}, {"address_open", broken}, {"one_try_closed", kept}},
	promiseConsentCloses: {{"consent_still_open", broken}, {"consent_closed", kept}},
	promiseWaitsAMinute:  {{"did_not_wait", broken}, {"waited_a_minute", kept}},
	promiseCountedOnce:   {{"counted_wrong", broken}, {"counted_right", kept}},
	promiseClosingStops:  {{"not_stopped", broken}, {"skipped_in_time", kept}, {"sent_anyway", undecided}},
	promiseLaunchedOnce:  {{"launched_again", broken}, {"launched_first", kept}, {"refused_again", kept}},
	promiseHalfBatch: {
		{"batch_unsettled", broken}, {"person_unsettled", broken}, {"asked_for_nothing", broken},
		{"person_settled", kept}, {"nothing_to_ask", kept}, {"batch_settled", told},
	},
	promiseNeverStops: {{"long_pause", broken}, {"short_pause", kept}},
	promiseCancelStops: {
		{"sent_after_cancel", broken}, {"still_waits", broken}, {"cancelled_wrong", broken},
		{"skipped", kept}, {"cancelled_right", told}, {"sent_before", told},
	},

	promiseReady:         readiness,
	promiseRetryWorks:    readiness,
	promiseNoNeedless:    {{"needless_call", broken}, {"needed_call", kept}},
	promiseErrorShown:    {{"error_late", broken}, {"error_never", broken}, {"wrong_repeats", broken}, {"error_in_time", kept}},
	promiseNotByItself:   {{"repeated_by_itself", broken}, {"not_repeated", kept}},
	promiseCorrectedOnce: {{"not_corrected", broken}, {"corrected", kept}},
	promiseWritingAgain:  goingOn,
}

var (
	goingOn   = []outcome{{"too_late", broken}, {"never_again", broken}, {"in_time", kept}, {"nobody_left", told}}
	readiness = []outcome{{"not_ready", broken}, {"ready", kept}}
)

// failures are the groups of people who got no message although the promise was kept.
var failures = []string{"failed", "not_reached", "refused_and_failed", "one_try_closed"}

// found puts something into a group. Only its first items are kept: the file of a run stays small.
func (p *proof) found(name string, i item) {
	const mostItems = 50
	at := slices.IndexFunc(p.Groups, func(g group) bool { return g.Name == name })
	if at < 0 {
		at = len(p.Groups)
		p.Groups = append(p.Groups, group{Name: name, Items: []item{}})
	}
	g := &p.Groups[at]
	g.Count++
	if len(g.Items) < mostItems {
		g.Items = append(g.Items, i)
	}
}

func (p *proof) count(names ...string) (n int) {
	for _, g := range p.Groups {
		if slices.Contains(names, g.Name) {
			n += g.Count
		}
	}
	return n
}

// addUp gives every group its meaning and counts. A group that nobody described breaks the promise: an
// audit that does not know what it saw must not be green.
func (p *proof) addUp(promise string) {
	order := outcomes[promise]
	place := func(name string) int {
		return slices.IndexFunc(order, func(o outcome) bool { return o.name == name })
	}
	p.Checked, p.Broken, p.Known, p.Undecided = 0, 0, 0, 0
	for i := range p.Groups {
		g := &p.Groups[i]
		g.Result = broken
		if at := place(g.Name); at >= 0 {
			g.Result = order[at].result
		}
		if (g.Result == kept || g.Result == told) && !slices.Contains(failures, g.Name) {
			g.Items = slices.DeleteFunc(g.Items, func(i item) bool { return !i.Delivery.IsZero() })
		}
		switch g.Result {
		case told:
			continue
		case undecided:
			p.Undecided += g.Count
			continue
		case broken:
			p.Broken += g.Count
		case knownLimit:
			p.Known += g.Count
		}
		p.Checked += g.Count
	}
	if p.Checked > 0 { // that nobody is in a bad group is part of the proof
		for _, o := range order {
			if (o.result == broken || o.result == knownLimit) && p.count(o.name) == 0 {
				p.Groups = append(p.Groups, group{Name: o.name, Result: o.result, Items: []item{}})
			}
		}
	}
	slices.SortStableFunc(p.Groups, func(a, b group) int { return place(a.Name) - place(b.Name) })
}

// tellStories adds to every person in the lists what the witnesses saw of them.
func (e *evidence) tellStories(list []verdict) {
	people, stories := map[domain.DeliveryID]person{}, map[domain.DeliveryID][]step{}
	for _, d := range e.people {
		people[d.ID] = d
	}
	arrivals, questions := map[domain.BatchID][]step{}, map[domain.BatchID][]step{}
	for _, r := range e.requests {
		if r.Answer != answerAccepted { // the acceptance itself says the same
			arrivals[r.Batch] = append(arrivals[r.Batch], r.step())
		}
	}
	for _, q := range e.questions {
		questions[q.Batch] = append(questions[q.Batch], q.step())
	}
	for _, r := range e.records {
		stories[r.Delivery] = slices.Concat(stories[r.Delivery], arrivals[r.Batch],
			[]step{{At: r.AcceptedAt, Kind: stepAccepted, Detail: string(r.Status), Code: r.ErrorCode}}, questions[r.Batch])
	}
	for _, c := range e.consents {
		kind := stepClosed
		if c.Allowed {
			kind = stepOpened
		}
		stories[c.Delivery] = append(stories[c.Delivery], step{At: c.At, Kind: kind})
	}
	for _, v := range list {
		for _, g := range v.Groups {
			for i := range g.Items {
				one := &g.Items[i]
				if one.Delivery.IsZero() {
					continue
				}
				if d, isOurs := people[one.Delivery]; isOurs {
					one.Channel, one.Status, one.Reason = d.Channel, string(d.Status), d.Reason
				}
				one.Steps = slices.SortedStableFunc(slices.Values(stories[one.Delivery]), byTime)
			}
		}
	}
}

func byTime(a, b step) int { return a.At.Compare(b.At) }

func (r arrival) step() step {
	return step{At: r.At, Kind: stepRequested, Detail: r.Answer, Code: r.RetryAfter}
}

func (q question) step() step {
	detail := "unknown"
	if q.Found > 0 {
		detail = "found"
	}
	return step{At: q.At, Kind: stepAsked, Detail: detail}
}

// batch is a request with the questions that followed it.
func (e *evidence) batch(id domain.BatchID, channel domain.Channel) item {
	i := item{Batch: id, Channel: channel}
	for _, r := range e.requests {
		if r.Batch == id {
			i.Steps = append(i.Steps, r.step())
		}
	}
	for _, q := range e.questions {
		if q.Batch == id {
			i.Steps = append(i.Steps, q.step())
		}
	}
	slices.SortStableFunc(i.Steps, byTime)
	return i
}

// received tells how many people of a channel got how many messages.
type received struct {
	Channel domain.Channel `json:"channel"`
	// People got none, one, two, three, and more messages.
	People [5]int `json:"people"`
}

// receivedBy counts only what was delivered. The witness is the provider.
func (e *evidence) receivedBy() (list []received) {
	copies := map[domain.DeliveryID]int{}
	for _, r := range e.records {
		if r.Status == domain.ResultDelivered {
			copies[r.Delivery]++
		}
	}
	for _, channel := range domain.Channels {
		next := received{Channel: channel}
		n := 0
		for _, d := range e.people {
			if d.Channel == channel {
				n++
				next.People[min(copies[d.ID], len(next.People)-1)]++
			}
		}
		if n > 0 {
			list = append(list, next)
		}
	}
	return list
}

// ids names the people of a group for the log.
func (g group) ids() string {
	var list []string
	for _, i := range g.Items {
		if !i.Delivery.IsZero() {
			list = append(list, i.Delivery.String())
		}
	}
	return strings.Join(list, " ")
}
