package scenario

import (
	"bytes"
	"cmp"
	"maps"
	"slices"
	"time"

	"smart-campaign-composer/internal/domain"
)

// Results of a promise, the worst first.
const (
	broken     = "broken"
	untested   = "untested"
	knownLimit = "known_limit"
	kept       = "kept"
)

var worstFirst = []string{broken, untested, knownLimit, kept}

// Reasons why a promise could not be tested, next to the reasons why a run ends early.
const (
	untestedNoEvidence = "no_evidence"
	untestedConsentGap = "consents_not_read"
)

// Promises that every run keeps.
const (
	promiseNobodyLost = "nobody_lost"
	promiseNoSecond   = "no_second_message"
	promiseNumbers    = "numbers_match"
	promiseConsent    = "consent_respected"
	promiseCompletes  = "completes_itself"
	promiseSpeed      = "within_speed"
)

// verdict is the judgement on one promise, with its proof.
type verdict struct {
	Promise string `json:"promise"`
	Fault   string `json:"fault,omitzero"` // empty for what every run promises
	Result  string `json:"result"`
	Reason  string `json:"reason,omitzero"` // why it is untested
	proof
}

// promise judges the evidence and changes nothing. It returns a reason when the evidence is not enough.
type promise struct {
	name  string
	judge func(*evidence) (p proof, reason string)
}

// catalog holds every promise that the runner knows.
var catalog = []promise{
	{promiseNobodyLost, nobodyLost},
	{promiseNoSecond, noSecondMessage},
	{promiseNumbers, numbersMatch},
	{promiseConsent, consentRespected},
	{promiseSpeed, withinSpeed},
	{promiseCompletes, completesItself},
}

// judge never answers "kept" without proof: nothing checked means that nothing was tested. A violation
// that was proven counts even when the rest of the evidence is missing.
func judge(e *evidence) []verdict {
	list := promised(e.faults)
	for i := range list {
		var found proof
		var reason string
		if v := &list[i]; v.Fault == "" {
			common := commonOf(e.faults)
			at := slices.IndexFunc(common, func(p promise) bool { return p.name == v.Promise })
			found, reason = common[at].judge(e)
		} else {
			f := e.faults[slices.IndexFunc(e.faults, func(f Fault) bool { return f.ID == v.Fault })]
			found, reason = faultJudges[v.Promise](e, f)
			if f.spec().ofProvider && e.facts[f.ID].Effects == 0 {
				found, reason = proof{}, untestedNoEffect // what did not happen can break nothing
			}
		}
		list[i].conclude(found, reason)
	}
	e.tellStories(list)
	return list
}

func (v *verdict) conclude(found proof, reason string) {
	found.addUp(v.Promise)
	v.proof, v.Result, v.Reason = found, kept, reason
	if v.Reason == "" && v.Checked == 0 {
		v.Reason = untestedNoEvidence
	}
	switch {
	case v.Broken > 0:
		v.Result, v.Reason = broken, ""
	case v.Reason != "":
		v.Result = untested
	case v.Known > 0:
		v.Result = knownLimit
	}
}

// commonOf are the promises that do not depend on a single fault.
func commonOf(faults []Fault) []promise {
	if isOfAI(faults) {
		return aiCatalog
	}
	return catalog
}

// limits are those that a person can watch while they run out.
var limits = map[string]time.Duration{promiseResumes: resumeLimit, promiseGoesOn: goOnLimit, promiseErrorShown: errorLimit}

// promised lists what a run with these faults has to keep, still without a result.
func promised(faults []Fault) []verdict {
	list := []verdict{}
	for _, p := range commonOf(faults) {
		list = append(list, verdict{Promise: p.name})
	}
	for _, f := range faults {
		if isOfAI(faults) && !f.spec().ofAI {
			continue // its promises are about the sending
		}
		for _, p := range f.spec().promises {
			// A channel that a fault closes does not have to go on.
			isEnded := !slices.ContainsFunc(domain.Channels[:], func(c domain.Channel) bool {
				return (f.hits(c) || p == promiseGoesOn) && !isClosing(faults, c)
			})
			if isEnded && (p == promiseResumes || p == promiseGoesOn) || len(faults) > 1 && p == promiseNeverStops {
				continue
			}
			list = append(list, verdict{Promise: p, Fault: f.ID, proof: proof{LimitMS: limits[p].Milliseconds()}})
		}
	}
	return list
}

// nothingTested is the judgement on a run whose evidence is gone.
func nothingTested(faults []Fault, reason string) []verdict {
	list := promised(faults)
	for i := range list {
		list[i].conclude(proof{}, reason)
	}
	return list
}

// worst is the result of the whole run.
func worst(list []verdict) string {
	for _, result := range worstFirst {
		if slices.ContainsFunc(list, func(v verdict) bool { return v.Result == result }) {
			return result
		}
	}
	return ""
}

// nobodyLost compares every person with the provider's records. Equal totals would hide that one person got
// two messages and another none.
func nobodyLost(e *evidence) (p proof, reason string) {
	if len(e.people) == 0 || e.records == nil {
		return p, untestedNoEvidence
	}
	records := map[domain.DeliveryID][]record{}
	for _, r := range e.records {
		records[r.Delivery] = append(records[r.Delivery], r)
	}
	late := e.lateDeliveries()
	found := map[domain.Channel]int64{}
	for _, d := range e.people {
		found[d.Channel]++
		switch {
		case late[d.ID], d.gaveUp() && e.has(d.Channel, promiseNobodyFailed): // another promise judges it
			p.found("judged_elsewhere", d.item())
		case !d.agrees(records[d.ID], slices.Contains(e.refused, d.ID)):
			p.found("lost", d.item())
		default:
			p.found(string(d.Status), d.item()) // delivered, failed or skipped
		}
		delete(records, d.ID)
	}
	for _, id := range slices.SortedFunc(maps.Keys(records), func(a, b domain.DeliveryID) int { return bytes.Compare(a[:], b[:]) }) {
		p.found("stranger", item{Delivery: id}) // the provider knows somebody whom we do not
	}
	for _, c := range e.stats {
		if n := found[c.Channel]; c.Target != n {
			p.found("target_differs", item{Channel: c.Channel, Values: []int64{c.Target, n}})
		}
	}
	return p, ""
}

// The provider's codes, written down a second time on purpose: the audit does not trust the table that the
// application uses.
const (
	codeUnreachable = "30003"
	codeStop        = "21610"
)

var reasonOf = map[domain.Channel]map[string]domain.FailReason{
	domain.SMS: {
		codeUnreachable: domain.Unreachable, "30005": domain.UnknownNumber, "30006": domain.Landline,
		"30007": domain.ContentRejected, "21211": domain.InvalidFormat, "21614": domain.InvalidFormat,
	},
	domain.Email: {
		"5.1.1": domain.MailboxNotFound, "5.1.3": domain.InvalidFormat, "5.2.2": domain.MailboxFull, "5.7.1": domain.ContentRejected,
	},
}

func (d person) item() item { return item{Delivery: d.ID} }

func failReason(channel domain.Channel, code string) domain.FailReason {
	return cmp.Or(reasonOf[channel][code], domain.UnrecognizedError)
}

// agrees tells whether our final state of a person is what the provider's records say.
func (d person) agrees(records []record, isRefused bool) bool {
	isDelivered, isOpen := false, false
	for _, r := range records {
		isDelivered = isDelivered || r.Status == domain.ResultDelivered
		isOpen = isOpen || r.Status != domain.ResultDelivered && !r.hasFailed()
	}
	switch d.Status {
	case domain.Delivered:
		return isDelivered
	case domain.Skipped:
		return !isDelivered && !isOpen
	case domain.Failed:
		if isDelivered || isOpen {
			return false
		}
		if len(records) == 0 {
			reason := domain.FailReason(d.Reason)
			return reason == domain.RecipientRejected && isRefused || reason == domain.UnresolvedVariable
		}
		last := records[len(records)-1]
		return last.ErrorCode != codeStop && failReason(d.Channel, last.ErrorCode) == domain.FailReason(d.Reason)
	default:
		return false // no final state
	}
}

func (r record) hasFailed() bool {
	return r.Status == domain.ResultUndelivered || r.Status == domain.ResultFailed
}

type addressKey struct {
	channel domain.Channel
	hash    string
}

// noSecondMessage looks at every address: an acceptance after the first one counts, delivered or not. Only a
// phone that was off makes a second one right.
func noSecondMessage(e *evidence) (p proof, reason string) {
	type address struct {
		last       record
		n          int
		isNeedless bool
		who        domain.DeliveryID // of the needless one
	}
	seen, late := map[addressKey]*address{}, e.lateDeliveries()
	var order []*address
	for _, r := range e.records {
		if late[r.Delivery] {
			continue // atMostThree judges them
		}
		key := addressKey{r.Channel, r.AddressHash}
		a, isSecond := seen[key]
		if !isSecond {
			a = &address{who: r.Delivery}
			seen[key], order = a, append(order, a)
		} else if !a.last.hasFailed() || a.last.ErrorCode != codeUnreachable {
			a.isNeedless, a.who = true, r.Delivery
		}
		a.last = r
		a.n++
	}
	for _, a := range order {
		name := "one_message"
		switch {
		case a.isNeedless:
			name = "needless_second"
		case a.n > 1:
			name = "allowed_repeat"
		}
		p.found(name, item{Delivery: a.who})
	}
	for _, d := range e.people {
		if late[d.ID] {
			p.found("judged_elsewhere", d.item())
		}
	}
	return p, ""
}

// numbersMatch compares the three places that count people.
func numbersMatch(e *evidence) (p proof, reason string) {
	if len(e.stats) == 0 || len(e.shown) == 0 || len(e.counted) == 0 {
		return p, untestedNoEvidence
	}
	keys := slices.Collect(maps.Keys(e.counted))
	for key, n := range e.tallies {
		if _, isCounted := e.counted[key]; !isCounted && n != 0 { // campaign_stats keeps used counters
			keys = append(keys, key)
		}
	}
	slices.SortFunc(keys, func(a, b tally) int {
		return cmp.Or(cmp.Compare(b.channel, a.channel), cmp.Compare(a.status, b.status), cmp.Compare(a.reason, b.reason))
	})
	for _, key := range keys {
		name, rows, counter := "rows_match", e.counted[key], e.tallies[key]
		if rows != counter {
			name = "rows_differ"
		}
		p.found(name, item{Channel: key.channel, Status: string(key.status), Reason: key.reason, Values: []int64{rows, counter}})
	}
	for _, c := range e.stats {
		var shown channelNumbers
		if i := slices.IndexFunc(e.shown, func(s channelNumbers) bool { return s.Channel == c.Channel }); i >= 0 {
			shown = e.shown[i]
		}
		seen := shown.byName()
		for i, n := range c.byName() {
			if n.count == 0 && seen[i].count == 0 && n.name != "target" {
				continue
			}
			name := "screen_matches"
			if n != seen[i] {
				name = "screen_differs"
			}
			p.found(name, item{Channel: c.Channel, Name: n.name, Values: []int64{n.count, seen[i].count}})
		}
	}
	return p, ""
}

type namedNumber struct {
	name  string
	count int64
}

func (c channelNumbers) byName() []namedNumber {
	return []namedNumber{
		{"target", c.Target}, {"delivered", c.Counts.Delivered}, {"awaiting", c.Counts.Awaiting}, {"pending", c.Counts.Pending},
		{"retry", c.Counts.Retry}, {"skipped", c.Counts.Skipped}, {"failed", c.Counts.Failed}, {"unconfirmed", c.Counts.Unconfirmed},
	}
}

const (
	// mostConsentGap: a consent that was changed is changed back after two minutes, so a longer gap may hide it.
	mostConsentGap = 2 * time.Minute
	// commitTime: a change carries the time at which it was made, but others see it only once it is committed.
	commitTime = time.Second
)

// consentRespected looks for messages to people whose consent was closed before the last check. The batch
// got its ID right before that check, and the ID holds the time.
func consentRespected(e *evidence) (p proof, reason string) {
	changes := map[domain.DeliveryID][]consentChange{}
	for _, c := range e.consents {
		changes[c.Delivery] = append(changes[c.Delivery], c)
	}
	for _, r := range e.records {
		closed, isClosed := closedAt(changes[r.Delivery], r.AcceptedAt)
		name := "consent_open"
		switch {
		case !isClosed:
		case closed.Before(r.Batch.Time().Add(-commitTime)):
			name = "closed_before"
		default:
			name = "closed_on_the_way"
		}
		p.found(name, item{Delivery: r.Delivery})
	}
	for _, d := range e.people { // the other side of the same promise, worth nothing without a message
		if len(e.records) > 0 && d.Status == domain.Skipped && domain.SkipReason(d.Reason) == domain.ConsentRevoked {
			p.found("stopped_by_consent", d.item())
		}
	}
	if e.consentGap > mostConsentGap {
		return p, untestedConsentGap
	}
	return p, ""
}

// closedAt tells since when the consent was closed at that moment. Whoever never changed it had given it.
func closedAt(changes []consentChange, at time.Time) (since time.Time, isClosed bool) {
	var last consentChange
	for _, c := range changes {
		if !c.At.After(at) && c.At.After(last.At) {
			last = c
		}
	}
	return last.At, !last.At.IsZero() && !last.Allowed
}

// completesItself: the campaign ended before the run lost its patience and cancelled it.
func completesItself(e *evidence) (p proof, reason string) {
	if e.status == "" {
		return p, untestedNoEvidence
	}
	name := "completed"
	if e.status != domain.CampaignCompleted {
		name = "not_completed"
	}
	p.found(name, item{Status: string(e.status)})
	return p, ""
}

// mostPerSecond is what a channel may send in any second, however many workers there are.
const mostPerSecond = 100

// speed is how fast a channel really was, by the clock of the provider.
type speed struct {
	channel domain.Channel
	busiest int       // people in the busiest second
	at      time.Time // the end of that second
	tooFast []arrival // refused by the provider, which keeps the same limit
}

func speedsOf(requests []arrival) (list []speed) {
	for _, channel := range domain.Channels {
		s := speed{channel: channel}
		var taken []arrival
		for _, r := range requests {
			switch {
			case r.Channel != channel:
			case r.IsTooFast:
				s.tooFast = append(s.tooFast, r)
			case slices.Contains([]string{answerAccepted, answerHeld, noReply, connectionLost, tooLate}, r.Answer):
				taken = append(taken, r)
			}
		}
		slices.SortFunc(taken, func(a, b arrival) int { return a.At.Compare(b.At) })
		first, sum := 0, 0
		for _, r := range taken {
			sum += r.Count
			for ; r.At.Sub(taken[first].At) >= time.Second; first++ {
				sum -= taken[first].Count
			}
			if sum > s.busiest {
				s.busiest, s.at = sum, r.At
			}
		}
		if s.busiest > 0 {
			list = append(list, s)
		}
	}
	return list
}

// withinSpeed looks at the busiest second of each channel.
func withinSpeed(e *evidence) (p proof, reason string) {
	for _, s := range e.speeds {
		name := "within_limit"
		if s.busiest > mostPerSecond {
			name = "over_limit"
		}
		p.found(name, item{Channel: s.channel, Values: []int64{int64(s.busiest)}})
		for _, r := range s.tooFast {
			p.found("refused_for_speed", item{Batch: r.Batch, Channel: s.channel, Steps: []step{r.step()}})
		}
	}
	return p, ""
}
