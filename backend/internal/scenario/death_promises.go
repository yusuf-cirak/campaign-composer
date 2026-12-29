package scenario

import (
	"cmp"
	"slices"
	"time"

	"smart-campaign-composer/internal/domain"
)

// Promises that belong to the death of a service.
const (
	promiseGoesOn      = "goes_on"
	promiseHalfBatch   = "half_batch_settled"
	promiseNeverStops  = "never_stops"
	promiseMissedFound = "missed_results_found"
	promiseCancelStops = "cancel_stops_rest"
)

// Reasons why a death proved nothing, next to those why a moment was missed.
const untestedMomentUnknown = "moment_unknown" // the runner died in the middle

// goOnLimit is how long a channel may stand still after a death: River finds a lost job after one to one and
// a half minutes, and a new leader has to be chosen first.
const goOnLimit = 150 * time.Second

func (e *evidence) deathsOf(f Fault) (list []death) {
	for _, d := range e.deaths {
		if d.Fault == f.ID {
			list = append(list, d)
		}
	}
	return list
}

func (e *evidence) catchOf(f Fault) (caught, bool) {
	i := slices.IndexFunc(e.catches, func(c caught) bool { return c.Fault == f.ID })
	if i < 0 {
		return caught{}, false
	}
	return e.catches[i], true
}

// noDeath tells why nothing died.
func (e *evidence) noDeath(f Fault) string {
	if c, isKnown := e.catchOf(f); isKnown && c.Missed != "" {
		return c.Missed
	}
	return untestedNoEffect
}

// goesOn: every channel sends again in time after the last death or return. Whatever else held a channel up
// and ended later counts as well.
func goesOn(e *evidence, f Fault) (p proof, reason string) {
	dead := e.deathsOf(f)
	if len(dead) == 0 {
		return p, e.noDeath(f)
	}
	p.LimitMS = goOnLimit.Milliseconds()
	over := time.Time{}
	for _, d := range dead {
		p.IsLeaderDead = p.IsLeaderDead || d.IsLeader
		end := d.At
		if f.Kind == postgresDeath {
			end = d.ReopenAt // nothing is sent without it
		}
		if end.After(over) {
			over = end
		}
	}
	for _, c := range e.stats {
		if isClosing(e.faults, c.Channel) {
			continue
		}
		at, isAccepted := acceptedAfter(e.requests, c.Channel, over)
		switch {
		case isAccepted:
			p.wentOn(c.Channel, e.lastObstacle(over, at), at, goOnLimit)
		case c.Counts.Pending+c.Counts.Retry > 0:
			p.found("never_again", item{Channel: c.Channel, Steps: []step{{At: over, Kind: stepOver}}})
		default:
			p.found("nobody_left", item{Channel: c.Channel})
		}
	}
	return p, p.nobodyLeft()
}

// lastObstacle is the latest end of a fault between two moments.
func (e *evidence) lastObstacle(from, to time.Time) time.Time {
	last := from
	consider := func(end time.Time) {
		if end.After(last) && !end.After(to) {
			last = end
		}
	}
	for _, f := range e.faults {
		if f.spec().service == "" {
			consider(f.ends(e.zero))
		}
	}
	for _, d := range e.deaths {
		consider(d.At)
		consider(d.ReopenAt)
	}
	return last
}

// neverStops looks for a pause in the sending. It is promised only when nothing else goes wrong.
func neverStops(e *evidence, f Fault) (p proof, reason string) {
	const longest = 10 * time.Second
	dead := e.deathsOf(f)
	if len(dead) == 0 {
		return p, e.noDeath(f)
	}
	p.LimitMS = longest.Milliseconds()
	last := map[domain.Channel]arrival{}
	var pauses []item
	for _, r := range e.requests {
		before, isKnown := last[r.Channel]
		last[r.Channel] = r
		if !isKnown || !r.At.After(dead[0].At) {
			continue
		}
		pauses = append(pauses, item{Channel: r.Channel, TookMS: r.At.Sub(before.At).Milliseconds(), Steps: []step{before.step(), r.step()}})
	}
	if len(pauses) == 0 {
		return p, untestedNobodyLeft
	}
	slices.SortStableFunc(pauses, func(a, b item) int { return cmp.Compare(b.TookMS, a.TookMS) })
	p.TookMS = pauses[0].TookMS
	for _, i := range pauses { // the longest ones are listed
		name := "short_pause"
		if i.TookMS > p.LimitMS {
			name = "long_pause"
		}
		p.found(name, i)
	}
	return p, ""
}

// missedFound: a text's result is sent once. What came while the api was dead can only be found by asking.
func missedFound(e *evidence, f Fault) (p proof, reason string) {
	dead := e.deathsOf(f)
	if len(dead) == 0 {
		return p, e.noDeath(f)
	}
	const travel = 5 * time.Second // of a result, at most
	for _, r := range e.requests {
		isMissed := r.Channel == domain.SMS && r.Answer == answerAccepted &&
			r.At.After(dead[0].At) && r.At.Add(travel).Before(dead[0].ReopenAt)
		if !isMissed {
			continue
		}
		p.askedAbout(e, r)
	}
	if len(p.Groups) == 0 {
		return p, untestedNoEffect
	}
	return p, ""
}

// caughtOf returns the proven moment, or the reason why there is none.
func (e *evidence) caughtOf(f Fault) (c caught, reason string) {
	c, isKnown := e.catchOf(f)
	switch {
	case isKnown && c.Missed != "":
		return c, c.Missed
	case !isKnown && len(e.deathsOf(f)) > 0:
		return c, untestedMomentUnknown
	case !isKnown:
		return c, untestedNoEffect
	}
	return c, ""
}

// halfBatch: what the dead worker left behind is settled in the way that belongs to the moment.
func halfBatch(e *evidence, f Fault) (p proof, reason string) {
	c, reason := e.caughtOf(f)
	if reason != "" {
		return p, reason
	}
	if f.Moment == momentChosen {
		// Nothing was written and nothing left, so there is nothing to ask about.
		for _, q := range e.questions {
			isSent := slices.ContainsFunc(e.requests, func(r arrival) bool { return r.Batch == q.Batch })
			if q.Channel == f.Channel && !isSent {
				p.found("asked_for_nothing", e.batch(q.Batch, q.Channel))
			}
		}
		if len(p.Groups) == 0 {
			p.found("nothing_to_ask", item{Channel: f.Channel})
		}
		return p, ""
	}
	isAsked := slices.ContainsFunc(e.questions, func(q question) bool { return q.Batch == *c.Batch && q.Found == 0 })
	// Without the notes in Valkey the provider has to tell.
	hasNotes := !slices.ContainsFunc(e.deaths, func(d death) bool { return d.Service == serviceValkey })
	isRight := false
	switch f.Moment {
	case momentRequested:
		isRight = isAsked && !e.isFound(*c.Batch)
	case momentAccepted:
		isRight = e.isFound(*c.Batch)
	case momentAnswered:
		isRight = hasNotes && !slices.Contains(e.unclear, *c.Batch) || !hasNotes && e.isFound(*c.Batch)
	}
	name := "batch_settled"
	if !isRight {
		name = "batch_unsettled"
	}
	p.found(name, e.batch(*c.Batch, f.Channel))
	records := e.recordsOf(f.Channel)
	status := map[domain.DeliveryID]domain.DeliveryStatus{}
	for _, d := range e.people {
		status[d.ID] = d.Status
	}
	for _, id := range c.People {
		inBatch, others := 0, 0
		for _, r := range records[id] {
			if r.Batch == *c.Batch {
				inBatch++
			} else {
				others++
			}
		}
		isSettled := inBatch == 1 // noSecondMessage judges a repeat that a phone made right
		if f.Moment == momentRequested {
			isSettled = inBatch == 0 && (others > 0 || status[id] == domain.Skipped)
		}
		name := "person_settled"
		if !isSettled {
			name = "person_unsettled"
		}
		p.found(name, item{Delivery: id})
	}
	return p, ""
}

// cancelStops: after the cancellation nobody is sent anything, and whoever waited is skipped, although the
// worker that did it died.
func cancelStops(e *evidence, f Fault) (p proof, reason string) {
	if _, reason := e.caughtOf(f); reason != "" {
		return p, reason
	}
	const onItsWay = time.Second // a request that left just before
	for _, r := range e.requests {
		if r.Channel == f.Channel && r.At.After(e.cancelledAt.Add(onItsWay)) {
			p.found("sent_after_cancel", e.batch(r.Batch, r.Channel))
		}
	}
	for _, c := range e.stats {
		if c.Channel != f.Channel {
			continue
		}
		name := "cancelled_right"
		if c.Status != domain.ChannelCancelled || c.CancelReason == nil || *c.CancelReason != domain.CancelledByUser {
			name = "cancelled_wrong"
		}
		p.found(name, item{Channel: c.Channel, Status: string(c.Status)})
	}
	records := e.recordsOf(f.Channel)
	for _, d := range e.people {
		if d.Channel != f.Channel {
			continue
		}
		name := "still_waits"
		switch {
		case len(records[d.ID]) > 0:
			name = "sent_before"
		case d.Status == domain.Skipped:
			name = "skipped"
		}
		p.found(name, d.item())
	}
	return p, ""
}
