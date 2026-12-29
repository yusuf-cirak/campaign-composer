package scenario

import (
	"slices"
	"strconv"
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
	promiseLaunchedOnce    = "launched_once"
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
	promiseLaunchedOnce:    launchedOnce,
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
		name := string(d.Status)
		switch {
		case d.gaveUp() && slices.Contains(e.refused, d.ID):
			name = "refused_by_plan"
		case d.gaveUp():
			name = "gave_up"
		case d.Status != domain.Delivered && d.Status != domain.Failed && d.Status != domain.Skipped:
			name = "no_result" // nobodyLost judges it
		}
		p.found(name, d.item())
	}
	return p, ""
}

// waitsAsAsked: after each 429 the next request comes no sooner than the provider allowed.
func waitsAsAsked(e *evidence, f Fault) (p proof, reason string) {
	var refused arrival
	for _, r := range e.requests {
		if r.Channel != f.Channel {
			continue
		}
		if allowed := refused.RetryAt; allowed != nil {
			name := "waited_until_date"
			if _, err := strconv.Atoi(refused.RetryAfter); err == nil {
				name = "waited_seconds"
			}
			if r.At.Before(*allowed) {
				name = "too_early"
			}
			p.found(name, item{Channel: r.Channel, TookMS: r.At.Sub(refused.At).Milliseconds(), Steps: []step{
				refused.step(), {At: *allowed, Kind: stepAllowed}, r.step(),
			}})
		}
		refused = r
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
			p.wentOn(c.Channel, e.lastEnd, at, limit)
		case c.Counts.Pending+c.Counts.Retry > 0:
			p.found("never_again", item{Channel: c.Channel, Steps: []step{{At: e.lastEnd, Kind: stepOver}}})
		default:
			p.found("nobody_left", item{Channel: c.Channel})
		}
	}
	return p, p.nobodyLeft()
}

// wentOn notes how long a channel needed after the last obstacle.
func (p *proof) wentOn(channel domain.Channel, over, at time.Time, limit time.Duration) {
	took, name := max(at.Sub(over), 0), "in_time"
	if took > limit {
		name = "too_late"
	}
	p.TookMS = max(p.TookMS, took.Milliseconds())
	p.found(name, item{Channel: channel, TookMS: took.Milliseconds(), Steps: []step{{At: over, Kind: stepOver}, {At: at, Kind: stepSentAgain}}})
}

// nobodyLeft is the reason when no channel had anybody left to send to.
func (p *proof) nobodyLeft() string {
	if n := p.count("nobody_left"); n > 0 && n == p.count("nobody_left", "in_time", "too_late", "never_again") {
		return untestedNobodyLeft
	}
	return ""
}

// acceptedAfter finds the first request that the provider accepted on the channel after a moment.
func acceptedAfter(requests []arrival, channel domain.Channel, moment time.Time) (time.Time, bool) {
	for _, r := range requests {
		isAccepted := r.Answer == answerAccepted || r.Answer == noReply || r.Answer == connectionLost || r.Answer == answerHeld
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
			name, i := "not_cancelled", item{Channel: c.Channel, Status: string(c.Status)}
			if c.CancelReason != nil && !isClosing(e.faults, c.Channel) {
				name, i.Reason = "cancelled", string(*c.CancelReason)
			}
			p.found(name, i)
		}
	}
	seen := item{Channel: f.Channel}
	for _, w := range e.waits {
		if w.Channel == f.Channel && !w.At.Before(f.starts(e.zero)) && w.Reason != "" {
			seen.Steps = append(seen.Steps, step{At: w.At, Kind: stepWaits, Detail: w.Reason})
		}
	}
	name := "reason_shown"
	if len(seen.Steps) == 0 {
		name = "silent"
	}
	p.found(name, seen)
	return p, ""
}

// unansweredFound: a request without an answer was asked about, and the provider knew the message.
func unansweredFound(e *evidence, f Fault) (p proof, reason string) {
	for _, r := range e.requests {
		if r.Channel == f.Channel && r.Answer == f.Kind {
			p.askedAbout(e, r)
		}
	}
	return p, ""
}

// askedAbout notes whether asking the provider found the messages of a request.
func (p *proof) askedAbout(e *evidence, r arrival) {
	name := "not_found"
	if e.isFound(r.Batch) {
		name = "found_by_asking"
	}
	p.found(name, e.batch(r.Batch, r.Channel))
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
			p.askedAbout(e, r)
		}
	}
	want := firstQuestion(f.Channel)
	for _, c := range e.firstChecks {
		if c.Channel != f.Channel {
			continue
		}
		p.PlannedMS = c.LongestMS
		const tolerance = 1000
		name := "planned_right"
		if c.ShortestMS < want.Milliseconds()-tolerance || c.LongestMS > want.Milliseconds()+tolerance {
			name = "planned_wrong"
		}
		p.found(name, item{Channel: c.Channel, Name: "first_question", Values: []int64{c.ShortestMS, c.LongestMS}})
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

// atMostThree: the same message on one channel, once and two repeats. More than one is a known limit, more
// than three is not.
func atMostThree(e *evidence, f Fault) (p proof, reason string) {
	late, records := e.lateDeliveries(), e.recordsOf(f.Channel)
	for _, d := range e.people {
		if d.Channel != f.Channel {
			continue
		}
		name := "more_messages"
		switch n := len(records[d.ID]); {
		case !late[d.ID]:
			name = "not_hit"
		case n > 3:
		case slices.Contains(domain.OpenStatuses, d.Status):
			name = "no_result"
		case n == 3:
			name = "three_messages"
		case n == 2:
			name = "two_messages"
		case d.agrees(records[d.ID], false):
			name = "one_message"
		default:
			name = "wrong_result"
		}
		p.found(name, d.item())
	}
	return p, ""
}

// onlyTheyFail: whom the provider refused has failed. nobodyLost finds those who failed without a refusal.
func onlyTheyFail(e *evidence, f Fault) (p proof, reason string) {
	for _, d := range e.people {
		hasFailed := d.Status == domain.Failed && domain.FailReason(d.Reason) == domain.RecipientRejected
		switch isRefused := slices.Contains(e.facts[f.ID].People, d.ID); {
		case isRefused && hasFailed:
			p.found("refused_and_failed", d.item())
		case isRefused:
			p.found("refused_not_failed", d.item())
		case d.Channel == f.Channel && !hasFailed:
			p.found("not_hit", d.item())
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
		i := item{Channel: c.Channel, Status: string(c.Status)}
		if c.CancelReason != nil {
			i.Reason = string(*c.CancelReason)
		}
		name := "stopped_too"
		switch {
		case c.Channel == f.Channel && c.Status == domain.ChannelCancelled && i.Reason == string(want):
			name = "cancelled_right"
		case c.Channel == f.Channel:
			name = "cancelled_wrong"
		case c.Status == domain.ChannelCompleted, isClosing(e.faults, c.Channel):
			name = "went_on"
		}
		p.found(name, i)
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
		isEarly := false
		for i := 1; i < len(list) && i <= len(retryWaits); i++ {
			isEarly = isEarly || list[i].AcceptedAt.Sub(list[i-1].AcceptedAt) < retryWaits[i-1]
		}
		name := "one_try"
		switch {
		case len(list) > len(retryWaits)+1:
			name = "fourth_repeat"
		case isEarly:
			name = "retried_early"
		case len(list) > 1 && list[len(list)-1].Status == domain.ResultDelivered:
			name = "reached_on_retry"
		case len(list) > 1:
			name = "not_reached"
		}
		p.found(name, item{Delivery: id})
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
		if gap := r.AcceptedAt.Sub(last); !last.IsZero() && gap > longestPause {
			p.found("others_waited", item{Channel: r.Channel, TookMS: gap.Milliseconds()})
		}
		last = r.AcceptedAt
	}
	return p, ""
}

// notRepeated: a landline gets one try, and its address is closed.
func notRepeated(e *evidence, f Fault) (p proof, reason string) {
	records := e.recordsOf(f.Channel)
	for _, id := range e.facts[f.ID].People {
		name := "one_try_closed"
		switch {
		case len(records[id]) != 1:
			name = "tried_again"
		case !slices.Contains(e.blocked, id):
			name = "address_open"
		}
		p.found(name, item{Delivery: id})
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
		accepted := records[id][0].AcceptedAt
		own := slices.DeleteFunc(slices.Clone(e.consents), func(c consentChange) bool { return c.Delivery != id })
		_, isClosed := closedAt(own, accepted)
		name := "consent_closed"
		if !isClosed && !slices.ContainsFunc(own, func(c consentChange) bool { return !c.Allowed && c.At.After(accepted) }) {
			name = "consent_still_open"
		}
		p.found(name, item{Delivery: id})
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
	var last arrival
	pause := item{Channel: f.Channel}
	n, isFirst := 0, true
	for _, r := range e.requests {
		if r.Channel != f.Channel {
			continue
		}
		if gap := r.At.Sub(last.At).Milliseconds(); n == 0 {
			isFirst = r.Batch == *batch
		} else if gap > pause.TookMS {
			pause.TookMS, pause.Steps = gap, []step{last.step(), r.step()}
		}
		last = r
		n++
	}
	p.TookMS = pause.TookMS
	if pause.TookMS >= time.Minute.Milliseconds() {
		p.found("waited_a_minute", pause)
		return p, ""
	}
	if !isFirst {
		return proof{}, untestedNotFirst
	}
	// The next batch is chosen before the result comes, so only the one after it can wait.
	if n < 3 {
		return proof{}, untestedNobodyLeft
	}
	p.found("did_not_wait", pause)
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
		name, i := "counted_right", d.item()
		i.Values = []int64{int64(d.Attempts), int64(len(records[d.ID]))}
		if i.Values[0] != i.Values[1] {
			name = "counted_wrong"
		}
		p.found(name, i)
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
		name := "not_stopped"
		switch {
		case isAccepted: // consentRespected judges it: the toggler may have opened the consent again
			name = "sent_anyway"
		case status[c.Delivery].Status == domain.Skipped && (skip == domain.ConsentRevoked || skip == domain.ChannelStopped):
			name = "skipped_in_time"
		}
		p.found(name, item{Delivery: c.Delivery})
	}
	if p.count("not_stopped", "skipped_in_time") == 0 {
		return p, untestedNoEffect
	}
	return p, ""
}

// approval is one answer to the request that launches the campaign.
type approval struct {
	At      time.Time `json:"at"`
	Version int64     `json:"version"`
	Code    string    `json:"code,omitzero"` // of the refusal; empty for the one that launched it
}

// launchedOnce: of several equal approvals exactly one starts the sending.
func launchedOnce(e *evidence, _ Fault) (p proof, reason string) {
	if len(e.approvals) < 2 {
		return p, untestedNoEffect
	}
	isLaunched := false
	for _, a := range e.approvals {
		name, detail := "refused_again", "refused"
		if a.Code == "" {
			name, detail = "launched_first", answerAccepted
			if isLaunched {
				name = "launched_again"
			}
			isLaunched = true
		}
		p.found(name, item{Steps: []step{{At: a.At, Kind: stepApproved, Detail: detail, Code: a.Code}}})
	}
	if !isLaunched {
		return p, untestedNoEvidence // the answer was lost
	}
	return p, ""
}
