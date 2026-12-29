package scenario

import (
	"slices"
	"testing"
	"time"

	"smart-campaign-composer/internal/domain"
)

// soundEvidence is a run in which everything went well: a delivery, a retry after a phone that was off, a
// landline, and somebody who was skipped because the consent was closed in time.
func soundEvidence() *evidence {
	launch := time.Now().Add(-time.Minute)
	batchAt := func(after time.Duration) (id domain.BatchID) {
		id = domain.NewBatchID()
		ms := launch.Add(after).UnixMilli()
		for i := range 6 {
			id[i] = byte(ms >> (8 * (5 - i)))
		}
		return id
	}
	people := []person{
		{ID: newDelivery(), Channel: sms, Status: domain.Delivered, Attempts: 1},
		{ID: newDelivery(), Channel: sms, Status: domain.Delivered, Attempts: 2},
		{ID: newDelivery(), Channel: sms, Status: domain.Failed, Reason: string(domain.Landline), Attempts: 1},
		{ID: newDelivery(), Channel: sms, Status: domain.Skipped, Reason: string(domain.ConsentRevoked)},
	}
	accepted := func(p person, hash string, after time.Duration, status domain.ResultStatus, code string) record {
		return record{
			Channel: sms, Delivery: p.ID, Batch: batchAt(after), AddressHash: hash, Status: status, ErrorCode: code,
			AcceptedAt: launch.Add(after + 50*time.Millisecond),
		}
	}
	numbers := []channelNumbers{{Channel: sms, Status: domain.ChannelCompleted, Target: 4, Counts: counts{Delivered: 2, Failed: 1, Skipped: 1}}}
	tallies := func() map[tally]int64 {
		return map[tally]int64{
			{sms, domain.Delivered, ""}:                          2,
			{sms, domain.Failed, string(domain.Landline)}:        1,
			{sms, domain.Skipped, string(domain.ConsentRevoked)}: 1,
			{sms, domain.Pending, ""}:                            0, // campaign_stats keeps used counters
		}
	}
	counted := tallies()
	delete(counted, tally{sms, domain.Pending, ""})
	return &evidence{
		status: domain.CampaignCompleted, stats: numbers, shown: slices.Clone(numbers), tallies: tallies(), counted: counted,
		people: people,
		records: []record{
			accepted(people[0], "a", 2*time.Second, domain.ResultDelivered, ""),
			accepted(people[1], "b", 2*time.Second, domain.ResultUndelivered, codeUnreachable),
			accepted(people[2], "c", 3*time.Second, domain.ResultUndelivered, "30006"),
			accepted(people[1], "b", 9*time.Second, domain.ResultDelivered, ""),
		},
		consents: []consentChange{
			{people[0].ID, false, launch.Add(20 * time.Second)}, // after the message
			{people[3].ID, false, launch.Add(time.Second)},
		},
	}
}

func newDelivery() domain.DeliveryID { return domain.DeliveryID(domain.NewBatchID()) }

// Every promise needs an example of evidence that breaks it at one place, and only it. A promise that no
// evidence can break would always be kept.
var breaking = map[string]map[string]func(*evidence){
	promiseNobodyLost: {
		"no final state":             func(e *evidence) { e.people[0].Status = domain.ProviderSent },
		"unconfirmed":                func(e *evidence) { e.people[0].Status = domain.Unconfirmed },
		"the provider delivered it":  func(e *evidence) { e.people[2].Status, e.records[2].Status = domain.Failed, domain.ResultDelivered },
		"the provider did not":       func(e *evidence) { e.records[0].Status, e.records[0].ErrorCode = domain.ResultUndelivered, "30006" },
		"another reason":             func(e *evidence) { e.people[2].Reason = string(domain.UnknownNumber) },
		"skipped although delivered": func(e *evidence) { e.people[1].Status = domain.Skipped },
		"never accepted":             func(e *evidence) { e.records = e.records[1:] },
		"refused by nobody": func(e *evidence) {
			e.people[2].Reason = string(domain.RecipientRejected)
			e.records = slices.Delete(e.records, 2, 3)
		},
		"a person less":   func(e *evidence) { e.people = e.people[:3] },
		"a stranger":      func(e *evidence) { e.records[0].Delivery = newDelivery() },
		"a target missed": func(e *evidence) { e.stats[0].Target, e.shown[0].Target = 5, 5 },
	},
	promiseNoSecond: {
		"after a delivery": func(e *evidence) { e.records = append(e.records, e.records[3]) },
		"after a landline": func(e *evidence) { e.records = append(e.records, e.records[2]) },
		"not delivered either": func(e *evidence) {
			again := e.records[0]
			again.Status, again.ErrorCode = domain.ResultUndelivered, codeUnreachable
			e.records = append(e.records, again)
		},
		"the same address of another person": func(e *evidence) { e.records[2].AddressHash = "a" },
	},
	promiseNumbers: {
		"the api shows another number": func(e *evidence) { e.shown[0].Counts.Delivered++ },
		"the api shows another target": func(e *evidence) { e.shown[0].Target++ },
		"a wrong counter":              func(e *evidence) { e.tallies[tally{domain.SMS, domain.Delivered, ""}]++ },
		"a counter for nobody":         func(e *evidence) { e.tallies[tally{domain.SMS, domain.Pending, ""}]++ },
	},
	promiseConsent: {
		"closed before the last check": func(e *evidence) { e.consents[0].At = e.records[0].Batch.Time().Add(-2 * time.Second) },
	},
	promiseCompletes: {
		"still sending": func(e *evidence) { e.status = domain.CampaignSending },
	},
}

func TestJudge_BreaksOnlyThePromiseThatWasBroken(t *testing.T) {
	t.Parallel()
	if got := judge(soundEvidence()); worst(got) != kept {
		t.Fatalf("sound evidence: %+v", got)
	}
	for _, p := range catalog {
		if len(breaking[p.name]) == 0 {
			t.Errorf("no evidence breaks %s", p.name)
		}
		for name, breakIt := range breaking[p.name] {
			t.Run(p.name+"/"+name, func(t *testing.T) {
				t.Parallel()
				e := soundEvidence()
				breakIt(e)
				for _, v := range judge(e) {
					want := kept
					if v.Promise == p.name {
						want = broken
					}
					if v.Result != want {
						t.Errorf("%s is %s %s, want %s", v.Promise, v.Result, v.Reason, want)
					}
				}
			})
		}
	}
}

func TestJudge_NeverKeepsWithoutProof(t *testing.T) {
	t.Parallel()
	for name, list := range map[string][]verdict{"empty": judge(&evidence{}), "lost": nothingTested(nil, endProviderRestarted)} {
		if len(list) != len(catalog) {
			t.Errorf("%s: %d promises", name, len(list))
		}
		for _, v := range list {
			if v.Result != untested || v.Reason == "" {
				t.Errorf("%s: %+v", name, v)
			}
		}
	}
}

func TestJudge_Consent(t *testing.T) {
	t.Parallel()
	e := soundEvidence()
	person, batch := e.people[0].ID, e.records[0].Batch.Time()
	find := func() verdict {
		list := judge(e)
		return list[slices.IndexFunc(list, func(v verdict) bool { return v.Promise == promiseConsent })]
	}
	// Closed while the request was on its way, or so shortly before that the check could not see it yet.
	for _, at := range []time.Time{batch.Add(20 * time.Millisecond), batch.Add(-100 * time.Millisecond)} {
		e.consents[0].At = at
		if v := find(); v.Result != kept || v.Undecided != 1 {
			t.Errorf("%+v", v)
		}
	}
	e.consents = []consentChange{{person, false, batch.Add(-10 * time.Second)}, {person, true, batch.Add(-5 * time.Second)}}
	if v := find(); v.Result != kept || v.Undecided != 0 {
		t.Errorf("given again: %+v", v)
	}
	e.consentGap = mostConsentGap + time.Second
	if v := find(); v.Result != untested || v.Reason != untestedConsentGap {
		t.Errorf("not read for long: %+v", v)
	}
	e.consents = e.consents[:1]
	if v := find(); v.Result != broken || !slices.Equal(v.Samples, []domain.DeliveryID{person}) {
		t.Errorf("a proven violation counts anyway: %+v", v)
	}
}

func TestJudge_RefusedPeopleAndSamples(t *testing.T) {
	t.Parallel()
	e := soundEvidence()
	e.people[2].Reason = string(domain.RecipientRejected)
	e.records = slices.Delete(e.records, 2, 3)
	e.refused = []domain.DeliveryID{e.people[2].ID}
	if p, _ := nobodyLost(e); p.Broken != 0 {
		t.Errorf("a person refused by plan: %+v", p)
	}
	for range 30 {
		e.people = append(e.people, person{ID: newDelivery(), Channel: domain.SMS, Status: domain.Pending})
	}
	if p, _ := nobodyLost(e); p.Broken != 31 || len(p.Samples) != 20 { // 30 people and the target
		t.Errorf("%d broken, %d samples", p.Broken, len(p.Samples))
	}
}

func TestWorst(t *testing.T) {
	t.Parallel()
	list := []verdict{}
	for _, step := range []struct{ add, want string }{{kept, kept}, {knownLimit, knownLimit}, {untested, untested}, {broken, broken}, {kept, broken}} {
		if list = append(list, verdict{Result: step.add}); worst(list) != step.want {
			t.Errorf("after %s the run is %s, want %s", step.add, worst(list), step.want)
		}
	}
}
