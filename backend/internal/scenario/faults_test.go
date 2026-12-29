package scenario

import (
	"errors"
	"slices"
	"testing"
	"time"

	"smart-campaign-composer/internal/domain"
)

const (
	sms   = domain.SMS
	email = domain.Email
)

// arrive adds a request that the provider got so long after the launch.
func (e *evidence) arrive(batch domain.BatchID, after time.Duration, answer string) {
	e.requests = append(e.requests, arrival{Channel: sms, Batch: batch, At: e.zero.Add(after), Answer: answer})
}

// hit builds evidence with one fault and lets the test add what the fault did.
func hit(f Fault, do func(*evidence, Fault)) func() (*evidence, Fault) {
	f.ID = "f"
	return func() (*evidence, Fault) {
		e := soundEvidence()
		e.faults, e.zero = []Fault{f}, e.records[0].AcceptedAt.Add(-2050*time.Millisecond)
		e.lastEnd = lastEnd(e.faults, e.zero)
		e.facts = map[string]faultFacts{"f": {ID: "f", Effects: 1}}
		do(e, f)
		return e, f
	}
}

func setPeople(e *evidence, people ...int) {
	facts := e.facts["f"]
	for _, i := range people {
		facts.People = append(facts.People, e.people[i].ID)
	}
	e.facts["f"] = facts
}

func outage(kind string) func() (*evidence, Fault) {
	return hit(Fault{Kind: kind, Channel: sms, Seconds: 30}, func(e *evidence, _ Fault) {
		e.arrive(domain.NewBatchID(), 5*time.Second, kind)
		e.arrive(domain.NewBatchID(), 60*time.Second, answerAccepted)
		e.waits = []waitSeen{{Channel: sms, Reason: "auth", At: e.zero.Add(6 * time.Second)}}
	})
}

type faultCase struct {
	sound  func() (*evidence, Fault)
	want   string // empty: kept
	breaks map[string]func(*evidence)
}

// faultCases hold, for every promise of a fault, evidence that keeps it and changes that break it. A
// promise that nothing can break would always be kept.
var faultCases = map[string]faultCase{
	promiseNobodyFailed: {outage(unavailable), "", map[string]func(*evidence){
		"gave up": func(e *evidence) {
			e.people[0].Status, e.people[0].Reason = domain.Failed, string(domain.UnknownOutcome)
		},
		"took a refusal": func(e *evidence) {
			e.people[0].Status, e.people[0].Reason = domain.Failed, string(domain.RecipientRejected)
		},
	}},
	promiseWaitsAsAsked: {hit(Fault{Kind: rateLimited, Channel: sms, Seconds: 30}, func(e *evidence, _ Fault) {
		e.arrive(domain.NewBatchID(), time.Second, rateLimited)
		e.requests[0].RetryAt, e.requests[0].RetryAfter = new(e.zero.Add(3*time.Second)), "2"
		e.arrive(domain.NewBatchID(), 3*time.Second, answerAccepted)
	}), "", map[string]func(*evidence){
		"came back too early": func(e *evidence) { e.requests[1].At = e.zero.Add(2 * time.Second) },
	}},
	promiseResumes: {outage(unavailable), "", map[string]func(*evidence){
		"too late": func(e *evidence) { e.requests[1].At = e.zero.Add(131 * time.Second) },
		"never":    func(e *evidence) { e.requests, e.stats[0].Counts.Pending = e.requests[:1], 1 },
	}},
	promiseWaitsOpenly: {outage(unauthorized), "", map[string]func(*evidence){
		"cancelled": func(e *evidence) { e.stats[0].CancelReason = new(domain.CancelledRejected) },
		"silent":    func(e *evidence) { e.waits = nil },
	}},
	promiseFoundByAsking: {hit(Fault{Kind: noReply, Channel: sms, Seconds: 30}, func(e *evidence, _ Fault) {
		e.arrive(e.records[0].Batch, 2*time.Second, noReply)
		e.questions = []question{{Channel: sms, Batch: e.records[0].Batch, At: e.zero.Add(20 * time.Second), Found: 1}}
	}), "", map[string]func(*evidence){
		"not asked": func(e *evidence) { e.questions = nil },
		"not found": func(e *evidence) { e.questions[0].Found = 0 },
	}},
	promiseResultsFound: {hit(Fault{Kind: webhookLost, Channel: sms, Seconds: 30}, func(e *evidence, _ Fault) {
		e.arrive(e.records[0].Batch, 2*time.Second, answerAccepted)
		e.questions = []question{{Channel: sms, Batch: e.records[0].Batch, At: e.zero.Add(30 * time.Second), Found: 1}}
		e.firstChecks = []firstCheck{{Channel: sms, People: 1, ShortestMS: 300_000, LongestMS: 300_000}}
	}), "", map[string]func(*evidence){
		"not asked":                func(e *evidence) { e.questions = nil },
		"planned to ask early":     func(e *evidence) { e.firstChecks[0].ShortestMS = 60_000 },
		"planned to ask late":      func(e *evidence) { e.firstChecks[0].LongestMS = 900_000 },
		"asked as if it was email": func(e *evidence) { e.firstChecks[0].ShortestMS, e.firstChecks[0].LongestMS = 900_000, 900_000 },
	}},
	promiseAtMostThree: {hit(Fault{Kind: tooLate, Channel: sms, Seconds: 30}, func(e *evidence, _ Fault) {
		e.arrive(e.records[0].Batch, 2*time.Second, tooLate)
		e.records = append(e.records, e.records[0], e.records[0])
	}), knownLimit, map[string]func(*evidence){
		"a fourth message": func(e *evidence) { e.records = append(e.records, e.records[0]) },
		"no final state":   func(e *evidence) { e.people[0].Status = domain.Unknown },
	}},
	promiseOnlyTheyFail: {hit(Fault{Kind: refusedPeople, Channel: sms}, func(e *evidence, _ Fault) {
		e.people[2].Reason = string(domain.RecipientRejected)
		e.records = slices.Delete(e.records, 2, 3)
		e.refused = []domain.DeliveryID{e.people[2].ID}
		setPeople(e, 2)
	}), "", map[string]func(*evidence){
		"another reason": func(e *evidence) { e.people[2].Reason = string(domain.Landline) },
		"not failed":     func(e *evidence) { e.people[2].Status = domain.Skipped },
	}},
	promiseOnlyThisChannel: {hit(Fault{Kind: refusedCampaign, Channel: sms}, func(e *evidence, _ Fault) {
		e.stats[0].Status, e.stats[0].CancelReason = domain.ChannelCancelled, new(domain.CancelledRejected)
		e.stats = append(e.stats, channelNumbers{Channel: email, Status: domain.ChannelCompleted})
		e.shown = slices.Clone(e.stats)
	}), "", map[string]func(*evidence){
		"went on":            func(e *evidence) { e.stats[0].Status = domain.ChannelCompleted },
		"wrong reason":       func(e *evidence) { e.stats[0].CancelReason = new(domain.CancelledContent) },
		"both are cancelled": func(e *evidence) { e.stats[1].Status = domain.ChannelCancelled },
	}},
	promiseSpacedRetries: {hit(Fault{Kind: phoneOff, Channel: sms}, func(e *evidence, _ Fault) { setPeople(e, 1) }), "", map[string]func(*evidence){
		"too early": func(e *evidence) { e.records[3].AcceptedAt = e.records[1].AcceptedAt.Add(4 * time.Second) },
		"a fourth repeat": func(e *evidence) {
			for i := range 3 {
				again := e.records[3]
				again.AcceptedAt = again.AcceptedAt.Add(time.Duration(i+1) * 30 * time.Second)
				e.records = append(e.records, again)
			}
		},
		"the others wait": func(e *evidence) { e.records[2].AcceptedAt = e.records[0].AcceptedAt.Add(11 * time.Second) },
	}},
	promiseNotRepeated: {hit(Fault{Kind: landline, Channel: sms}, func(e *evidence, _ Fault) {
		setPeople(e, 2)
		e.blocked = []domain.DeliveryID{e.people[2].ID}
	}), "", map[string]func(*evidence){
		"repeated":            func(e *evidence) { e.records = append(e.records, e.records[2]) },
		"the address is open": func(e *evidence) { e.blocked = nil },
	}},
	promiseConsentCloses: {hit(Fault{Kind: stopReply, Channel: sms}, func(e *evidence, _ Fault) { setPeople(e, 0) }), "", map[string]func(*evidence){
		"stays open":     func(e *evidence) { e.consents = e.consents[1:] },
		"only opened":    func(e *evidence) { e.consents[0].Allowed = true },
		"of another one": func(e *evidence) { e.consents[0].Delivery = e.people[1].ID },
	}},
	promiseWaitsAMinute: {hit(Fault{Kind: unknownError, Channel: sms}, func(e *evidence, _ Fault) {
		e.records[0].Status, e.records[0].ErrorCode = domain.ResultUndelivered, "39999"
		e.people[0].Status, e.people[0].Reason = domain.Failed, string(domain.UnrecognizedError)
		e.arrive(e.records[0].Batch, 2*time.Second, answerAccepted)
		e.arrive(e.records[2].Batch, 3*time.Second, answerAccepted)
		e.arrive(e.records[3].Batch, 64*time.Second, answerAccepted)
	}), "", map[string]func(*evidence){
		"went on": func(e *evidence) { e.requests[2].At = e.zero.Add(30 * time.Second) },
	}},
	promiseCountedOnce: {hit(Fault{Kind: webhookTwice, Channel: sms, Seconds: 30}, func(*evidence, Fault) {}), "", map[string]func(*evidence){
		"counted twice":        func(e *evidence) { e.people[0].Attempts = 2 },
		"a repeat not counted": func(e *evidence) { e.people[1].Attempts = 1 },
	}},
	promiseClosingStops: {hit(Fault{Kind: consentClosed, Channel: sms}, func(e *evidence, _ Fault) {
		e.closings = []closing{{Fault: "f", Delivery: e.people[3].ID, At: e.zero.Add(time.Second)}}
	}), "", map[string]func(*evidence){
		"still waits": func(e *evidence) { e.people[3].Status, e.people[3].Reason = domain.Pending, "" },
		"another end": func(e *evidence) { e.people[3].Reason = string(domain.AddressBlocked) },
	}},
	promiseLaunchedOnce: {hit(Fault{Kind: approvedAgain}, func(e *evidence, _ Fault) {
		e.approvals = []approval{{At: e.zero, Code: domain.ErrAlreadyLaunched.Code}, {At: e.zero}, {At: e.zero.Add(time.Second), Code: domain.ErrStaleVersion.Code}}
	}), "", map[string]func(*evidence){
		"both at once":   func(e *evidence) { e.approvals[0].Code = "" },
		"a later repeat": func(e *evidence) { e.approvals[2].Code = "" },
	}},
	promiseGoesOn: {hit(Fault{Kind: postgresDeath, Seconds: 30}, func(e *evidence, _ Fault) {
		e.die("postgres", 2500*time.Millisecond)
		e.arrive(domain.NewBatchID(), 2600*time.Millisecond, answerAccepted) // was on its way
		e.arrive(domain.NewBatchID(), 60*time.Second, answerAccepted)
	}), "", map[string]func(*evidence){
		"too late": func(e *evidence) { e.requests[1].At = e.deaths[0].ReopenAt.Add(151 * time.Second) },
		"never":    func(e *evidence) { e.requests, e.stats[0].Counts.Pending = e.requests[:1], 1 },
	}},
	promiseHalfBatch: {atMoment(momentAccepted, func(e *evidence, _ Fault) { asked(e, e.records[0].Batch, 1) }), "", map[string]func(*evidence){
		"sent again": func(e *evidence) { e.records = append(e.records, e.records[0]) },
	}},
	promiseNeverStops: {hit(Fault{Kind: valkeyDeath, Seconds: 30}, func(e *evidence, _ Fault) {
		e.arrive(domain.NewBatchID(), time.Second, answerAccepted)
		e.die(serviceValkey, 2*time.Second)
		e.arrive(domain.NewBatchID(), 3*time.Second, answerAccepted)
	}), "", map[string]func(*evidence){
		"stood still": func(e *evidence) { e.requests[1].At = e.zero.Add(12 * time.Second) },
	}},
	promiseMissedFound: {hit(Fault{Kind: apiDeath, Seconds: 30}, func(e *evidence, _ Fault) {
		e.die("api", time.Second)
		e.arrive(e.records[0].Batch, 2*time.Second, answerAccepted)
		asked(e, e.records[0].Batch, 1)
	}), "", map[string]func(*evidence){
		"not asked": func(e *evidence) { e.questions = nil },
	}},
	promiseCancelStops: {hit(Fault{Kind: workerDeath, Channel: sms, Moment: momentCancelling, Seconds: 30, Count: 1}, func(e *evidence, _ Fault) {
		e.die("worker", 10*time.Second)
		e.catches, e.cancelledAt = []caught{{Fault: "f"}}, e.zero.Add(10*time.Second)
		e.arrive(e.records[3].Batch, 9*time.Second, answerAccepted)
		e.stats[0].Status, e.stats[0].CancelReason = domain.ChannelCancelled, new(domain.CancelledByUser)
		e.shown = slices.Clone(e.stats)
	}), "", map[string]func(*evidence){
		"sent afterwards": func(e *evidence) { e.requests[0].At = e.zero.Add(12 * time.Second) },
		"still waits":     func(e *evidence) { e.people[3].Status = domain.Pending },
		"not cancelled":   func(e *evidence) { e.stats[0].Status = domain.ChannelCompleted },
	}},
}

// die adds a container that died so long after the launch and came back half a minute later.
func (e *evidence) die(service string, after time.Duration) {
	at := e.zero.Add(after)
	e.deaths = append(e.deaths, death{Fault: "f", Service: service, Container: "c", At: at, ReopenAt: at.Add(30 * time.Second)})
}

func atMoment(moment string, do func(*evidence, Fault)) func() (*evidence, Fault) {
	return hit(Fault{Kind: workerDeath, Channel: sms, Moment: moment, Seconds: 30, Count: 1}, func(e *evidence, f Fault) {
		e.die("worker", 2500*time.Millisecond)
		e.catches = []caught{{Fault: "f", Batch: &e.records[0].Batch, People: []domain.DeliveryID{e.people[0].ID}}}
		e.arrive(e.records[0].Batch, 2*time.Second, answerHeld)
		e.arrive(e.records[3].Batch, 80*time.Second, answerAccepted)
		do(e, f)
	})
}

func asked(e *evidence, batch domain.BatchID, found int) {
	e.questions = append(e.questions, question{Channel: sms, Batch: batch, At: e.zero.Add(70 * time.Second), Found: found})
}

func TestJudge_EveryMomentHasItsOwnWay(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		moment string
		do     func(*evidence, Fault)
		want   string
	}{
		"chosen": {momentChosen, func(*evidence, Fault) {}, kept},
		"chosen, and asked about a batch that nobody sent": {momentChosen, func(e *evidence, _ Fault) { asked(e, domain.NewBatchID(), 0) }, broken},
		"requested": {momentRequested, func(e *evidence, _ Fault) {
			asked(e, *e.catches[0].Batch, 0)
			e.records[0].Batch = domain.NewBatchID()
		}, kept},
		"requested, and sent again without asking": {momentRequested, func(e *evidence, _ Fault) { e.records[0].Batch = domain.NewBatchID() }, broken},
		"requested, and forgotten": {momentRequested, func(e *evidence, _ Fault) {
			asked(e, *e.catches[0].Batch, 0)
			e.records = e.records[1:]
		}, broken},
		"accepted":                   {momentAccepted, func(e *evidence, _ Fault) { asked(e, *e.catches[0].Batch, 1) }, kept},
		"accepted, and never asked":  {momentAccepted, func(*evidence, Fault) {}, broken},
		"answered":                   {momentAnswered, func(*evidence, Fault) {}, kept},
		"answered, and unclear":      {momentAnswered, func(e *evidence, _ Fault) { e.unclear = []domain.BatchID{*e.catches[0].Batch} }, broken},
		"answered without Valkey":    {momentAnswered, func(e *evidence, _ Fault) { e.die(serviceValkey, 0); asked(e, *e.catches[0].Batch, 1) }, kept},
		"answered, nobody was asked": {momentAnswered, func(e *evidence, _ Fault) { e.die(serviceValkey, 0) }, broken},
		"missed":                     {momentAccepted, func(e *evidence, _ Fault) { e.catches[0].Missed = missedMoment }, untested},
		"the runner died as well":    {momentAccepted, func(e *evidence, _ Fault) { e.catches = nil }, untested},
	} {
		e, _ := atMoment(tt.moment, func(e *evidence, f Fault) {
			batch := *e.catches[0].Batch
			e.catches[0].Batch = &batch
			tt.do(e, f)
		})()
		if v := verdictOf(e, promiseHalfBatch); v.Result != tt.want {
			t.Errorf("%s: %+v", name, v)
		}
	}
}

func TestJudge_NeverStopsOnlyWhenAlone(t *testing.T) {
	t.Parallel()
	for _, n := range []int{1, 2} {
		faults := []Fault{{ID: "v", Kind: valkeyDeath, Seconds: 30}, {ID: "x", Kind: landline, Channel: sms}}[:n]
		has := slices.ContainsFunc(promised(faults), func(v verdict) bool { return v.Promise == promiseNeverStops })
		if has != (n == 1) {
			t.Errorf("%d faults: %t", n, has)
		}
	}
}

func verdictOf(e *evidence, name string) verdict {
	list := judge(e)
	return list[slices.IndexFunc(list, func(v verdict) bool { return v.Promise == name && v.Fault == "f" })]
}

func TestJudge_EveryFaultPromiseCanBreak(t *testing.T) {
	t.Parallel()
	for name := range faultJudges {
		tt, isKnown := faultCases[name]
		if !isKnown || len(tt.breaks) == 0 {
			t.Errorf("no evidence breaks %s", name)
			continue
		}
		want := kept
		if tt.want != "" {
			want = tt.want
		}
		e, _ := tt.sound()
		if v := verdictOf(e, name); v.Result != want {
			t.Errorf("%s with sound evidence: %+v", name, v)
		}
		for what, breakIt := range tt.breaks {
			e, _ := tt.sound()
			breakIt(e)
			if v := verdictOf(e, name); v.Result != broken {
				t.Errorf("%s, %s: %+v", name, what, v)
			}
		}
		// The common promises do not object to what the fault rightly did.
		if e, _ := tt.sound(); worst(judge(e)) == broken {
			t.Errorf("%s: %+v", name, judge(e))
		}
	}
	for _, s := range specs {
		if len(s.promises) == 0 {
			t.Errorf("%s promises nothing", s.kind)
		}
		for _, p := range s.promises {
			if faultJudges[p] == nil {
				t.Errorf("nobody judges %s", p)
			}
		}
	}
}

func TestJudge_FaultWithoutEffectProvesNothing(t *testing.T) {
	t.Parallel()
	for name, tt := range faultCases {
		e, f := tt.sound()
		if !f.spec().ofProvider {
			e.closings, e.deaths, e.catches, e.calls, e.approvals = nil, nil, nil, nil, nil
		}
		e.facts = map[string]faultFacts{}
		if v := verdictOf(e, name); v.Result != untested || v.Reason != untestedNoEffect {
			t.Errorf("%s: %+v", name, v)
		}
	}
	// The channel was through before the campaign could be refused, so it was not cancelled either.
	e, f := faultCases[promiseOnlyThisChannel].sound()
	e.facts = map[string]faultFacts{}
	for i := range e.stats {
		e.stats[i].Status, e.stats[i].CancelReason = domain.ChannelCompleted, nil
	}
	if v := verdictOf(e, promiseOnlyThisChannel); v.Result != untested || v.Reason != untestedNoEffect {
		t.Errorf("%s: %+v", f.Kind, v)
	}
	// It came when everybody had been served.
	e, _ = outage(unavailable)()
	e.requests = e.requests[:1]
	if v := verdictOf(e, promiseResumes); v.Result != untested || v.Reason != untestedNobodyLeft {
		t.Errorf("%+v", v)
	}
	// Later batches had already proved that the text is fine, so nothing has to wait.
	e, _ = faultCases[promiseWaitsAMinute].sound()
	e.requests[0].Batch, e.requests[1].Batch = e.requests[1].Batch, e.requests[0].Batch
	e.requests[2].At = e.zero.Add(5 * time.Second)
	if v := verdictOf(e, promiseWaitsAMinute); v.Result != untested || v.Reason != untestedNotFirst {
		t.Errorf("%+v", v)
	}
}

// Whoever failed because we gave up is judged by the fault that caused it, but only where it was.
func TestJudge_GivingUpIsNotLost(t *testing.T) {
	t.Parallel()
	e, _ := outage(unavailable)()
	faultCases[promiseNobodyFailed].breaks["gave up"](e)
	if p := verdictOn(e, promiseNobodyLost); p.Broken != 0 {
		t.Errorf("%+v", p)
	}
	e.faults[0].Channel = email
	if p := verdictOn(e, promiseNobodyLost); p.Broken != 1 {
		t.Errorf("another channel: %+v", p)
	}
}

func TestCheck_RefusesWhatNobodyCouldJudge(t *testing.T) {
	t.Parallel()
	one := func(kind string, channel domain.Channel, at, seconds int) []Fault {
		return []Fault{{ID: "a", Kind: kind, Channel: channel, At: at, Seconds: seconds}}
	}
	with := func(kind string, channel domain.Channel, at, seconds int, more ...Fault) []Fault {
		return append(one(kind, channel, at, seconds), more...)
	}
	worker := func(moment string, at int) Fault {
		return Fault{ID: "b", Kind: workerDeath, Channel: sms, Moment: moment, At: at, Seconds: 30, Count: 1}
	}
	for name, tt := range map[string]struct {
		faults []Fault
		code   string
	}{
		"nothing":               {nil, ""},
		"unknown":               {one("x", sms, 0, 0), "unknown_fault"},
		"wrong channel":         {one(phoneOff, email, 0, 0), "fault_not_on_channel"},
		"no channel":            {one(rateLimited, "", 0, 30), "fault_not_on_channel"},
		"a channel too many":    {one(unreachable, sms, 0, 30), "fault_not_on_channel"},
		"odd duration":          {one(rateLimited, sms, 0, 31), "duration_not_allowed"},
		"no duration":           {one(rateLimited, sms, 0, 0), "duration_not_allowed"},
		"duration not possible": {one(phoneOff, sms, 0, 30), "duration_not_allowed"},
		"before the launch":     {one(rateLimited, sms, -1, 30), "start_not_allowed"},
		"after the end":         {one(rateLimited, sms, 301, 30), "start_not_allowed"},
		"unreachable and an answer": {with(unreachable, "", 0, 30, Fault{ID: "b", Kind: unavailable, Channel: email, At: 29, Seconds: 30}),
			conflictUnreachable},
		"one after the other": {with(unreachable, "", 0, 30, Fault{ID: "b", Kind: unavailable, Channel: email, At: 30, Seconds: 30}), ""},
		"unreachable and refused people": {with(refusedPeople, sms, 0, 0, Fault{ID: "b", Kind: unreachable, At: 60, Seconds: 30}),
			conflictUnreachable},
		"closed twice":          {with(refusedText, sms, 0, 0, Fault{ID: "b", Kind: refusedCampaign, Channel: sms, At: 200}), conflictTwoClosers},
		"both closed":           {with(refusedText, sms, 0, 0, Fault{ID: "b", Kind: refusedCampaign, Channel: email}), ""},
		"the same twice":        {with(rateLimited, sms, 0, 30, Fault{ID: "b", Kind: rateLimited, Channel: sms, At: 10, Seconds: 30}), conflictSameTwice},
		"the same later":        {with(rateLimited, sms, 0, 30, Fault{ID: "b", Kind: rateLimited, Channel: sms, At: 30, Seconds: 30}), ""},
		"lost and late":         {with(webhookLost, sms, 0, 30, Fault{ID: "b", Kind: webhookLate, Channel: sms, At: 60, Seconds: 30}), conflictLostWebhook},
		"twice and lost":        {with(webhookTwice, sms, 0, 30, Fault{ID: "b", Kind: webhookLost, Channel: sms, Seconds: 30}), conflictLostWebhook},
		"lost and late apart":   {with(webhookLost, sms, 0, 30, Fault{ID: "b", Kind: webhookLate, Channel: email, Seconds: 30}), ""},
		"no worker dies":        {[]Fault{{ID: "a", Kind: workerDeath, Seconds: 30}}, "count_not_allowed"},
		"too many workers":      {[]Fault{{ID: "a", Kind: workerDeath, Seconds: 30, Count: 4}}, "count_not_allowed"},
		"count of another one":  {[]Fault{{ID: "a", Kind: valkeyDeath, Seconds: 30, Count: 1}}, "count_not_allowed"},
		"odd moment":            {[]Fault{{ID: "a", Kind: workerDeath, Channel: sms, Seconds: 30, Count: 1, Moment: "x"}}, "moment_not_allowed"},
		"moment of another one": {[]Fault{{ID: "a", Kind: apiDeath, Seconds: 30, Moment: momentChosen}}, "moment_not_allowed"},
		"moment of no channel":  {[]Fault{{ID: "a", Kind: workerDeath, Seconds: 30, Count: 1, Moment: momentChosen}}, "fault_not_on_channel"},
		"workers twice": {[]Fault{{ID: "a", Kind: workerDeath, Seconds: 30, Count: 1},
			{ID: "b", Kind: workerDeath, Channel: sms, Moment: momentChosen, At: 10, Seconds: 30, Count: 1}}, conflictTwoDeaths},
		"accepted while refused":        {with(unavailable, sms, 0, 30, worker(momentAccepted, 10)), conflictNoRequest},
		"accepted while unreachable":    {with(unreachable, "", 0, 30, worker(momentAnswered, 10)), conflictNoRequest},
		"accepted afterwards":           {with(unavailable, sms, 0, 30, worker(momentAccepted, 30)), ""},
		"requested while refused":       {with(unavailable, sms, 0, 30, worker(momentRequested, 10)), ""},
		"accepted on the other channel": {with(unavailable, email, 0, 30, worker(momentAccepted, 10)), ""},
		"moment without Postgres":       {with(postgresDeath, "", 0, 30, worker(momentChosen, 10)), conflictNoPostgres},
		"all workers without Postgres":  {with(postgresDeath, "", 0, 30, Fault{ID: "b", Kind: workerDeath, At: 10, Seconds: 30, Count: 3}), ""},
		"cancelled and refused":         {with(refusedText, sms, 0, 0, worker(momentCancelling, 10)), conflictTwoClosers},
		"two faults of the AI":          {[]Fault{{ID: "a", Kind: aiError}, {ID: "b", Kind: aiBroken}}, conflictTwoAI},
		"the AI and the sending":        {[]Fault{{ID: "a", Kind: aiError}, {ID: "b", Kind: landline, Channel: sms}}, conflictAISending},
		"the AI and a moment":           {[]Fault{{ID: "a", Kind: aiError}, worker(momentChosen, 0)}, conflictAISending},
		"the AI and dead services": {[]Fault{{ID: "a", Kind: aiSilence}, {ID: "b", Kind: workerDeath, Seconds: 30, Count: 3},
			{ID: "c", Kind: apiDeath, Seconds: 30}, {ID: "d", Kind: postgresDeath, Seconds: 30}, {ID: "e", Kind: valkeyDeath, Seconds: 30}}, ""},
		"the writer killed twice": {[]Fault{{ID: "a", Kind: aiWorkerDeath}, {ID: "b", Kind: workerDeath, Seconds: 30, Count: 1}}, conflictTwoDeaths},
		"the AI later":            {[]Fault{{ID: "a", Kind: aiError, At: 5}}, "start_not_allowed"},
		"answers take turns":      {with(rateLimited, sms, 0, 30, Fault{ID: "b", Kind: unavailable, Channel: sms, Seconds: 30}), ""},
	} {
		err := check(tt.faults)
		var refused *domain.Error
		switch {
		case tt.code == "" && err != nil:
			t.Errorf("%s: %v", name, err)
		case tt.code != "" && (!errors.As(err, &refused) || refused.Code != tt.code || refused.Kind != domain.Unprocessable):
			t.Errorf("%s: %v, want %s", name, err, tt.code)
		}
	}
	for name, faults := range map[string][]Fault{
		"no id":   {{Kind: phoneOff, Channel: sms}},
		"odd id":  {{ID: "A b", Kind: phoneOff, Channel: sms}},
		"same id": {{ID: "a", Kind: phoneOff, Channel: sms}, {ID: "a", Kind: landline, Channel: sms}},
	} {
		if err := check(faults); !errors.Is(err, domain.ErrInvalidRequest) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// A fault that no ready-made scenario has would never be tried.
func TestPresets_HoldEveryFault(t *testing.T) {
	t.Parallel()
	used := map[string]bool{}
	for _, p := range presets {
		if err := check(p.Faults); err != nil {
			t.Errorf("%s: %v", p.ID, err)
		}
		for _, f := range p.Faults {
			used[f.Kind] = true
		}
	}
	for _, s := range specs {
		if !used[s.kind] {
			t.Errorf("no preset has %s", s.kind)
		}
	}
}
