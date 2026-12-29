package scenario

import (
	"slices"
	"time"

	"smart-campaign-composer/internal/domain"
)

// Promises that belong to a kind of fault.
const (
	promiseNobodyFailed    = "nobody_failed"
	promiseWaitsAsAsked    = "waits_as_asked"
	promiseResumes         = "resumes"
	promiseWaitsOpenly     = "waits_openly"
	promiseFoundByAsking   = "found_by_asking"
	promiseResultsFound    = "results_found"
	promiseAtMostThree     = "at_most_three"
	promiseOnlyTheyFail    = "only_they_fail"
	promiseOnlyThisChannel = "only_this_channel_stops"
	promiseSpacedRetries   = "spaced_retries"
	promiseNotRepeated     = "not_repeated"
	promiseConsentCloses   = "consent_closes"
	promiseWaitsAMinute    = "waits_a_minute"
	promiseCountedOnce     = "counted_once"
	promiseClosingStops    = "closing_stops_message"
)

// faultJudges judge one fault each. They return a reason when the evidence is not enough.
var faultJudges = map[string]func(*evidence, Fault) (p proof, reason string){
	promiseNobodyFailed:    nobodyFailed,
	promiseWaitsAsAsked:    waitsAsAsked,
	promiseResumes:         resumes,
	promiseWaitsOpenly:     waitsOpenly,
	promiseFoundByAsking:   unansweredFound,
	promiseResultsFound:    resultsFound,
	promiseAtMostThree:     atMostThree,
	promiseOnlyTheyFail:    onlyTheyFail,
	promiseOnlyThisChannel: onlyThisChannel,
	promiseSpacedRetries:   spacedRetries,
	promiseNotRepeated:     notRepeated,
	promiseConsentCloses:   consentCloses,
	promiseWaitsAMinute:    waitsAMinute,
	promiseCountedOnce:     countedOnce,
	promiseClosingStops:    closingStops,
	promiseGoesOn:          goesOn,
	promiseHalfBatch:       halfBatch,
	promiseNeverStops:      neverStops,
	promiseMissedFound:     missedFound,
	promiseCancelStops:     cancelStops,
	promiseErrorShown:      errorShown,
	promiseNotByItself:     notByItself,
	promiseRetryWorks:      retryCompletes,
	promiseCorrectedOnce:   correctedOnce,
	promiseWritingAgain:    writingRestarts,
}

// Reasons why a fault proved nothing.
const (
	untestedNoEffect   = "no_effect"
	untestedNobodyLeft = "nobody_waiting"
	untestedNotFirst   = "not_first_batch"
)

// resumeLimit is the computed worst case of 88 seconds with some room.
const resumeLimit = 100 * time.Second

// has tells whether a fault with this promise was on the channel.
func (e *evidence) has(channel domain.Channel, name string) bool {
	return slices.ContainsFunc(e.faults, func(f Fault) bool {
		return f.hits(channel) && slices.Contains(f.spec().promises, name)
	})
}

// lateDeliveries are the people of requests that the provider accepted much too late. They may get more than
// one message, which is a known limit with a promise of its own.
func (e *evidence) lateDeliveries() map[domain.DeliveryID]bool {
	batches := map[domain.BatchID]bool{}
	for _, r := range e.requests {
		batches[r.Batch] = batches[r.Batch] || r.Answer == tooLate
	}
	late := map[domain.DeliveryID]bool{}
	for _, r := range e.records {
		if batches[r.Batch] {
			late[r.Delivery] = true
		}
	}
	return late
}

func (e *evidence) recordsOf(channel domain.Channel) map[domain.DeliveryID][]record {
	list := map[domain.DeliveryID][]record{}
	for _, r := range e.records {
		if r.Channel == channel {
			list[r.Delivery] = append(list[r.Delivery], r)
		}
	}
	return list
}

// gaveUp tells whether the application ended this person by itself, without a result from the provider.
func (d person) gaveUp() bool {
	return d.Status == domain.Failed && slices.Contains(
		[]domain.FailReason{domain.RecipientRejected, domain.UnknownOutcome, domain.Expired}, domain.FailReason(d.Reason))
}

func nobodyFailed(e *evidence, f Fault) (p proof, reason string) {
	for _, d := range e.people {
		if !f.hits(d.Channel) {
			continue
		}
		p.Checked++
		if d.gaveUp() && !slices.Contains(e.refused, d.ID) {
			p.against(d.ID)
		}
	}
	return p, ""
}

// waitsAsAsked: after each 429 the next request comes no sooner than the provider allowed.
func waitsAsAsked(e *evidence, f Fault) (p proof, reason string) {
	var allowed *time.Time
	for _, r := range e.requests {
		if r.Channel != f.Channel {
			continue
		}
		if allowed != nil {
			p.Checked++
			if r.At.Before(*allowed) {
				p.Broken++
			}
		}
		allowed = r.RetryAt
	}
	return p, ""
}

// resumes: the channel sends again in time after the last fault. Times count from there, because a later
// fault may hold the channel up as well.
func resumes(e *evidence, f Fault) (p proof, reason string) {
	return e.resumedWithin(f, f.ends(e.zero), resumeLimit)
}

func (e *evidence) resumedWithin(f Fault, over time.Time, limit time.Duration) (p proof, reason string) {
	p.LimitMS = limit.Milliseconds()
	for _, c := range e.stats {
		if !f.hits(c.Channel) || isClosing(e.faults, c.Channel) {
			continue
		}
		at, isResumed := acceptedAfter(e.requests, c.Channel, over)
		switch {
		case isResumed:
			took := max(at.Sub(e.lastEnd), 0)
			p.Checked++
			p.TookMS = max(p.TookMS, took.Milliseconds())
			if took > limit {
				p.Broken++
			}
		case c.Counts.Pending+c.Counts.Retry > 0:
			p.Checked++
			p.Broken++
		default:
			reason = untestedNobodyLeft
		}
	}
	if p.Checked > 0 {
		reason = "" // the other channel had nobody left
	}
	return p, reason
}

// acceptedAfter finds the first request that the provider accepted on the channel after a moment.
func acceptedAfter(requests []arrival, channel domain.Channel, moment time.Time) (time.Time, bool) {
	for _, r := range requests {
		isAccepted := r.Answer == answerAccepted || r.Answer == noReply || r.Answer == answerHeld
		if r.Channel == channel && isAccepted && r.At.After(moment) {
			return r.At, true
		}
	}
	return time.Time{}, false
}

// waitsOpenly: the channel stands still and says why, instead of being cancelled.
func waitsOpenly(e *evidence, f Fault) (p proof, reason string) {
	for _, c := range e.stats {
		if c.Channel == f.Channel {
			p.Checked = 2
			if c.CancelReason != nil && !isClosing(e.faults, c.Channel) {
				p.Broken++
			}
		}
	}
	isSeen := slices.ContainsFunc(e.waits, func(w waitSeen) bool {
		return w.Channel == f.Channel && !w.At.Before(f.starts(e.zero)) && w.Reason != ""
	})
	if !isSeen {
		p.Broken++
	}
	return p, ""
}

// unansweredFound: a request without an answer was asked about, and the provider knew the message.
func unansweredFound(e *evidence, f Fault) (p proof, reason string) {
	for _, r := range e.requests {
		if r.Channel == f.Channel && r.Answer == noReply {
			p.Checked++
			if !e.isFound(r.Batch) {
				p.Broken++
			}
		}
	}
	return p, ""
}

func (e *evidence) isFound(batch domain.BatchID) bool {
	return slices.ContainsFunc(e.questions, func(q question) bool { return q.Batch == batch && q.Found > 0 })
}

// resultsFound: without webhooks every batch was asked about. The first question was planned at the time that
// the rules give; the run only brought it forward.
func resultsFound(e *evidence, f Fault) (p proof, reason string) {
	for _, r := range e.requests {
		isDuring := !r.At.Before(f.starts(e.zero)) && r.At.Before(f.ends(e.zero))
		if r.Channel == f.Channel && r.Answer == answerAccepted && isDuring {
			p.Checked++
			if !e.isFound(r.Batch) {
				p.Broken++
			}
		}
	}
	want := firstQuestion(f.Channel)
	for _, c := range e.firstChecks {
		if c.Channel != f.Channel {
			continue
		}
		p.Checked++
		p.PlannedMS = c.LongestMS
		const tolerance = 1000
		if c.ShortestMS < want.Milliseconds()-tolerance || c.LongestMS > want.Milliseconds()+tolerance {
			p.Broken++
		}
	}
	return p, ""
}

// firstQuestion is when the application asks about a message that has no result (spec §6).
func firstQuestion(channel domain.Channel) time.Duration {
	if channel == domain.Email {
		return 15 * time.Minute
	}
	return 5 * time.Minute
}

// atMostThree: the first message and two repeats. More than one is a known limit, more than three is not.
func atMostThree(e *evidence, f Fault) (p proof, reason string) {
	const most = 3
	late, records := e.lateDeliveries(), e.recordsOf(f.Channel)
	for _, d := range e.people {
		if d.Channel != f.Channel || !late[d.ID] {
			continue
		}
		p.Checked++
		switch n := len(records[d.ID]); {
		case n > most, slices.Contains(domain.OpenStatuses, d.Status):
			p.against(d.ID)
		case n > 1, !d.agrees(records[d.ID], false):
			p.Known++
		}
	}
	return p, ""
}

// onlyTheyFail: whom the provider refused has failed. nobodyLost finds those who failed without a refusal.
func onlyTheyFail(e *evidence, f Fault) (p proof, reason string) {
	for _, d := range e.people {
		if slices.Contains(e.facts[f.ID].People, d.ID) {
			p.Checked++
			if d.Status != domain.Failed || domain.FailReason(d.Reason) != domain.RecipientRejected {
				p.against(d.ID)
			}
		}
	}
	return p, ""
}

// onlyThisChannel: the refused channel is cancelled for the right reason and the other one is not.
func onlyThisChannel(e *evidence, f Fault) (p proof, reason string) {
	want := domain.CancelledRejected
	if f.Kind == refusedText {
		want = domain.CancelledContent
	}
	for _, c := range e.stats {
		p.Checked++
		isRight := c.Status == domain.ChannelCompleted || isClosing(e.faults, c.Channel)
		if c.Channel == f.Channel {
			isRight = c.Status == domain.ChannelCancelled && c.CancelReason != nil && *c.CancelReason == want
		}
		if !isRight {
			p.Broken++
		}
	}
	return p, ""
}

var retryWaits = []time.Duration{5 * time.Second, 10 * time.Second, 20 * time.Second}

// spacedRetries: a phone that is off is tried three more times with growing pauses, and the others do not
// wait for it.
func spacedRetries(e *evidence, f Fault) (p proof, reason string) {
	records := e.recordsOf(f.Channel)
	hit := map[domain.DeliveryID]bool{}
	for _, id := range e.facts[f.ID].People {
		hit[id] = true
		list := records[id]
		isBroken := len(list) > len(retryWaits)+1
		for i := 1; i < len(list) && i <= len(retryWaits); i++ {
			isBroken = isBroken || list[i].AcceptedAt.Sub(list[i-1].AcceptedAt) < retryWaits[i-1]
		}
		p.Checked++
		if isBroken {
			p.against(id)
		}
	}
	isAlone := !slices.ContainsFunc(e.faults, func(other Fault) bool {
		return other.spec().service != "" || other.hits(f.Channel) && (other.spec().answers || other.spec().blocks || other.spec().closes || other.Kind == unknownError)
	})
	if !isAlone {
		return p, ""
	}
	const longestPause = 10 * time.Second
	var last time.Time
	for _, r := range e.records {
		if r.Channel != f.Channel || hit[r.Delivery] {
			continue
		}
		if !last.IsZero() && r.AcceptedAt.Sub(last) > longestPause {
			p.Broken++
		}
		last = r.AcceptedAt
	}
	return p, ""
}

// notRepeated: a landline gets one try, and its address is closed.
func notRepeated(e *evidence, f Fault) (p proof, reason string) {
	records := e.recordsOf(f.Channel)
	for _, id := range e.facts[f.ID].People {
		p.Checked++
		if len(records[id]) != 1 || !slices.Contains(e.blocked, id) {
			p.against(id)
		}
	}
	return p, ""
}

// consentCloses looks at the history and not at the end: the consent toggler may have opened it again.
func consentCloses(e *evidence, f Fault) (p proof, reason string) {
	records := e.recordsOf(f.Channel)
	for _, id := range e.facts[f.ID].People {
		if len(records[id]) == 0 {
			continue
		}
		p.Checked++
		accepted := records[id][0].AcceptedAt
		own := slices.DeleteFunc(slices.Clone(e.consents), func(c consentChange) bool { return c.Delivery != id })
		_, isClosed := closedAt(own, accepted)
		if !isClosed && !slices.ContainsFunc(own, func(c consentChange) bool { return !c.Allowed && c.At.After(accepted) }) {
			p.against(id)
		}
	}
	if e.consentGap > mostConsentGap {
		return p, untestedConsentGap
	}
	return p, ""
}

// waitsAMinute: a whole batch with an error that nobody knows stops the channel for a minute, unless an
// earlier delivery has already proved that the text is fine.
func waitsAMinute(e *evidence, f Fault) (p proof, reason string) {
	var batch *domain.BatchID
	for _, r := range e.records {
		if r.Channel == f.Channel && r.hasFailed() && r.ErrorCode == unknownCode(f.Channel) {
			batch = &r.Batch
			break
		}
	}
	if batch == nil {
		return p, untestedNoEffect
	}
	var last time.Time
	var longest time.Duration
	isFirst := true
	for _, r := range e.requests {
		if r.Channel != f.Channel {
			continue
		}
		if last.IsZero() {
			isFirst = r.Batch == *batch
		} else {
			longest = max(longest, r.At.Sub(last))
		}
		last = r.At
	}
	p.Checked, p.TookMS = 1, longest.Milliseconds()
	if longest >= time.Minute {
		return p, ""
	}
	if !isFirst {
		return proof{}, untestedNotFirst
	}
	// The next batch is chosen before the result comes, so only the one after it can wait.
	n := 0
	for _, r := range e.requests {
		if r.Channel == f.Channel {
			n++
		}
	}
	if n < 3 {
		return proof{}, untestedNobodyLeft
	}
	p.Broken++
	return p, ""
}

func unknownCode(channel domain.Channel) string {
	if channel == domain.Email {
		return "5.9.9"
	}
	return "39999"
}

// countedOnce: a result that comes late, twice or in another order changes a person once. Every acceptance
// is one attempt, however often its result came.
func countedOnce(e *evidence, f Fault) (p proof, reason string) {
	records, late := e.recordsOf(f.Channel), e.lateDeliveries()
	for _, d := range e.people {
		if d.Channel != f.Channel || late[d.ID] {
			continue
		}
		p.Checked++
		if d.Attempts != len(records[d.ID]) {
			p.against(d.ID)
		}
	}
	return p, ""
}

// closingStops: nobody whose consent the run closed in time gets the message.
func closingStops(e *evidence, f Fault) (p proof, reason string) {
	records := e.recordsOf(f.Channel)
	status := map[domain.DeliveryID]person{}
	for _, d := range e.people {
		status[d.ID] = d
	}
	for _, c := range e.closings {
		if c.Fault != f.ID {
			continue
		}
		isAccepted := slices.ContainsFunc(records[c.Delivery], func(r record) bool { return r.AcceptedAt.After(c.At) })
		skip := domain.SkipReason(status[c.Delivery].Reason)
		switch {
		case isAccepted: // consentRespected judges it: the toggler may have opened the consent again
			p.Undecided++
		case status[c.Delivery].Status == domain.Skipped && (skip == domain.ConsentRevoked || skip == domain.ChannelStopped):
			p.Checked++
		default:
			p.Checked++
			p.against(c.Delivery)
		}
	}
	if p.Checked == 0 {
		return p, untestedNoEffect
	}
	return p, ""
}
