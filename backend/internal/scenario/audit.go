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
)

// verdict is the judgement on one promise, with its proof.
type verdict struct {
	Promise string `json:"promise"`
	Fault   string `json:"fault,omitzero"` // empty for what every run promises
	Result  string `json:"result"`
	Reason  string `json:"reason,omitzero"` // why it is untested
	proof
}

// proof counts what was compared. A person is only a delivery id.
type proof struct {
	Checked   int   `json:"checked"`
	Broken    int   `json:"broken"`
	Undecided int   `json:"undecided"` // may have happened before or after the last check
	Known     int   `json:"known"`     // people within a known limit
	TookMS    int64 `json:"took_ms,omitzero"`
	LimitMS   int64 `json:"limit_ms,omitzero"`
	PlannedMS int64 `json:"planned_ms,omitzero"` // what the application would have waited
	// IsLeaderDead: one of the dead workers led River, which finds the lost jobs.
	IsLeaderDead bool                `json:"is_leader_dead,omitzero"`
	Samples      []domain.DeliveryID `json:"samples"`
}

// against notes a person who proves that the promise was broken.
func (p *proof) against(person domain.DeliveryID) {
	const mostSamples = 20
	p.Broken++
	if len(p.Samples) < mostSamples {
		p.Samples = append(p.Samples, person)
	}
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
	return list
}

func (v *verdict) conclude(found proof, reason string) {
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
	if v.Samples == nil {
		v.Samples = []domain.DeliveryID{}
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
		list = append(list, verdict{Promise: p.name, proof: proof{Samples: []domain.DeliveryID{}}})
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
			list = append(list, verdict{Promise: p, Fault: f.ID, proof: proof{
				Samples: []domain.DeliveryID{}, LimitMS: limits[p].Milliseconds(),
			}})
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
		p.Checked++
		found[d.Channel]++
		isElsewhere := late[d.ID] || d.gaveUp() && e.has(d.Channel, promiseNobodyFailed) // another promise judges it
		if !isElsewhere && !d.agrees(records[d.ID], slices.Contains(e.refused, d.ID)) {
			p.against(d.ID)
		}
		delete(records, d.ID)
	}
	for _, id := range slices.SortedFunc(maps.Keys(records), func(a, b domain.DeliveryID) int { return bytes.Compare(a[:], b[:]) }) {
		p.against(id) // the provider knows somebody whom we do not
	}
	for _, c := range e.stats {
		if c.Target != found[c.Channel] {
			p.Broken++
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

// noSecondMessage counts every acceptance after the first one, delivered or not. Only a phone that was off
// makes a second one right.
func noSecondMessage(e *evidence) (p proof, reason string) {
	last, late := map[addressKey]record{}, e.lateDeliveries()
	for _, r := range e.records {
		if late[r.Delivery] {
			continue // atMostThree judges them
		}
		key := addressKey{r.Channel, r.AddressHash}
		before, isSecond := last[key]
		if isSecond && (!before.hasFailed() || before.ErrorCode != codeUnreachable) {
			p.against(r.Delivery)
		}
		p.Checked++
		last[key] = r
	}
	return p, ""
}

// numbersMatch compares the three places that count people.
func numbersMatch(e *evidence) (p proof, reason string) {
	if len(e.stats) == 0 || len(e.shown) == 0 || len(e.counted) == 0 {
		return p, untestedNoEvidence
	}
	stored := maps.Clone(e.tallies)
	for key, n := range e.counted {
		p.Checked++
		if stored[key] != n {
			p.Broken++
		}
		delete(stored, key)
	}
	for _, n := range stored {
		if n != 0 {
			p.Broken++
		}
	}
	for _, c := range e.stats {
		p.Checked++
		isShown := slices.ContainsFunc(e.shown, func(s channelNumbers) bool {
			return s.Channel == c.Channel && s.Target == c.Target && s.Counts == c.Counts
		})
		if !isShown {
			p.Broken++
		}
	}
	return p, ""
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
		p.Checked++
		closed, isClosed := closedAt(changes[r.Delivery], r.AcceptedAt)
		switch {
		case !isClosed:
		case closed.Before(r.Batch.Time().Add(-commitTime)):
			p.against(r.Delivery)
		default:
			p.Undecided++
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
	p.Checked = 1
	if e.status != domain.CampaignCompleted {
		p.Broken = 1
	}
	return p, ""
}
