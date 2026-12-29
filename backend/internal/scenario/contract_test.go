package scenario

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"flag"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"smart-campaign-composer/internal/domain"
)

var update = flag.Bool("update", false, "write the examples that the web tests read")

const examples = "../contract/testdata/scenario"

func testRunID(n byte) RunID { return RunID{0x01, 0x99, 0, 0, 0, 0, 0x70, 0, 0x80, 15: n} }

var testZero = time.Date(2026, time.March, 4, 9, 30, 0, 0, time.UTC)

func second(n float64) time.Time { return testZero.Add(time.Duration(n * float64(time.Second))) }

// exampleRun is a run of a preset, as a screen sees it so many seconds after the launch.
func exampleRun(id byte, preset string, now float64, change func(*run)) state {
	r := newRun(&Runner{}, start{Run: testRunID(id), Preset: preset, Campaign: domain.CampaignID(testRunID(id + 100))})
	for _, p := range presets {
		if p.ID == preset {
			r.start.Faults = p.Faults
		}
	}
	r.began, r.zero = second(-3), testZero
	r.events = []Event{{At: second(-3), Source: sourceRunner, Kind: "run_started"}}
	if change != nil {
		change(r)
	}
	s := r.state(domain.OwnerID{})
	s.ServerTime = second(now)
	return s
}

func exampleServices(change func(map[string]*container)) *gateStatus {
	list := []container{
		{Service: "api", ID: "a1"}, {Service: "postgres", ID: "b1"}, {Service: serviceValkey, ID: "c1"},
		{Service: "worker", ID: "d1"}, {Service: "worker", ID: "d2"}, {Service: "worker", ID: "d3"},
	}
	byID := map[string]*container{}
	for i := range list {
		list[i].IsRunning, list[i].IsHealthy, list[i].StartedAt = true, true, new(second(-600))
		byID[list[i].ID] = &list[i]
	}
	if change != nil {
		change(byID)
	}
	return &gateStatus{Containers: list}
}

func exampleNumbers(at float64, sms, email channelNumbers) *numbers {
	sms.Channel, sms.Target, email.Channel, email.Target = domain.SMS, 3000, domain.Email, 5000
	return &numbers{ReadAt: second(at), Channels: []channelNumbers{sms, email}}
}

func launched(at float64) []Event {
	return []Event{
		{At: second(-1), Source: sourcePostgres, Kind: eventReady}, {At: second(at), Source: sourceRunner, Kind: "launched"},
	}
}

// inOutage: the texts wait for the provider, two workers are dead, and so is Postgres.
func inOutage(r *run) {
	r.waitingFor = waitSending
	r.events = append(append(r.events, launched(0)...),
		Event{At: second(5), Source: "provider", Kind: eventFaultStarted, Channel: domain.SMS, Fault: "outage"},
		Event{At: second(5.4), Source: "provider", Kind: eventFirstEffect, Channel: domain.SMS, Fault: "outage"},
		Event{At: second(6), Source: sourcePostgres, Kind: eventWaits, Channel: domain.SMS, Reason: "unavailable", Until: new(second(66))},
		Event{At: second(14), Source: "gate", Kind: eventDied, Service: "worker", Container: "d1"},
		Event{At: second(14.2), Source: "gate", Kind: eventDied, Service: "worker", Container: "d2"},
		Event{At: second(15), Source: sourcePostgres, Kind: eventInterrupted, Job: 41},
	)
	r.containers = exampleServices(func(c map[string]*container) {
		for _, id := range []string{"d1", "d2"} {
			c[id].IsRunning, c[id].IsHealthy, c[id].DiedAt = false, false, new(second(14))
		}
		c["b1"].IsHealthy = false
	})
	r.numbers = exampleNumbers(38,
		channelNumbers{Status: domain.ChannelSending, Counts: counts{Delivered: 400, Awaiting: 100, Pending: 2500}, Wait: &wait{Reason: domain.PausedUnavailable, Until: second(66)}},
		channelNumbers{Status: domain.ChannelSending, Counts: counts{Delivered: 700, Awaiting: 300, Pending: 3950, Skipped: 50}})
}

// withEveryResult ends with one promise of each result.
func withEveryResult(r *run) {
	inOutage(r)
	r.waitingFor = ""
	r.containers = exampleServices(nil)
	r.events = append(r.events,
		Event{At: second(65), Source: "provider", Kind: eventFaultEnded, Channel: domain.SMS, Fault: "outage"},
		Event{At: second(74), Source: "gate", Kind: eventOpened, Service: "worker", Container: "d1"},
		Event{At: second(77), Source: "gate", Kind: eventServiceReady, Service: "worker", Container: "d1"},
		Event{At: second(96), Source: sourcePostgres, Kind: eventRescued, Job: 41},
		Event{At: second(97), Source: "provider", Kind: eventResumed, Channel: domain.Email, Fault: "worker"},
		Event{At: second(98), Source: "provider", Kind: eventAsked, Channel: domain.Email},
		Event{At: second(101), Source: "provider", Kind: eventResumed, Channel: domain.SMS, Fault: "outage"},
		Event{At: second(128), Source: sourcePostgres, Kind: eventChannelEnded, Channel: domain.SMS},
		Event{At: second(141), Source: sourcePostgres, Kind: eventChannelEnded, Channel: domain.Email},
		Event{At: second(142), Source: sourceRunner, Kind: "promises_checked"},
		Event{At: second(142.5), Source: sourceRunner, Kind: eventRunEnded},
	)
	r.numbers = exampleNumbers(141,
		channelNumbers{Status: domain.ChannelCompleted, Counts: counts{Delivered: 2960, Skipped: 40}},
		channelNumbers{Status: domain.ChannelCompleted, Counts: counts{Delivered: 4950, Skipped: 50}})
	r.start.Faults = append(slices.Clone(r.start.Faults), Fault{ID: "late", Kind: tooLate, Channel: domain.SMS, At: 5, Seconds: halfMinute})
	list := promised(r.start.Faults)
	person := func(n byte, channel domain.Channel, status domain.DeliveryStatus, steps ...step) item {
		return item{Delivery: domain.DeliveryID(testRunID(200 + n)), Channel: channel, Status: string(status), Steps: steps}
	}
	accepted := func(at float64, status domain.ResultStatus, code string) step {
		return step{At: second(at), Kind: stepAccepted, Detail: string(status), Code: code}
	}
	wentOn := func(channel domain.Channel, over, at float64) item {
		return item{Channel: channel, TookMS: int64((at - over) * 1000), Steps: []step{{At: second(over), Kind: stepOver}, {At: second(at), Kind: stepSentAgain}}}
	}
	fine := person(2, domain.SMS, domain.Delivered, accepted(3, domain.ResultDelivered, ""))
	twice := person(3, domain.SMS, domain.Delivered,
		accepted(2, domain.ResultUndelivered, codeUnreachable), accepted(8, domain.ResultDelivered, ""))
	proofs := map[string]proof{
		promiseNobodyLost: {Groups: []group{
			{Name: "lost", Count: 1, Items: []item{person(1, domain.Email, domain.Failed, accepted(4, domain.ResultDelivered, ""))}},
			{Name: "delivered", Count: 7908, Items: []item{fine, twice}}, {Name: "skipped", Count: 90, Items: []item{}},
		}},
		promiseNoSecond: {Groups: []group{
			{Name: "one_message", Count: 7898, Items: []item{fine}}, {Name: "allowed_repeat", Count: 12, Items: []item{twice}},
		}},
		promiseNumbers: {Groups: []group{{Name: "screen_matches", Count: 6, Items: []item{
			{Channel: domain.SMS, Name: "delivered", Values: []int64{2960, 2960}},
		}}}},
		promiseSpeed: {Groups: []group{
			{Name: "within_limit", Count: 2, Items: []item{{Channel: domain.SMS, Values: []int64{100}}, {Channel: domain.Email, Values: []int64{100}}}},
			{Name: "refused_for_speed", Count: 1, Items: []item{{Batch: domain.BatchID(testRunID(211)), Channel: domain.Email,
				Steps: []step{{At: second(19), Kind: stepRequested, Detail: rateLimited}}}}},
		}},
		promiseNobodyFailed: {Groups: []group{{Name: "delivered", Count: 2960, Items: []item{fine}}, {Name: "skipped", Count: 40, Items: []item{}}}},
		promiseResumes:      {TookMS: 36000, LimitMS: 100000, Groups: []group{{Name: "in_time", Count: 1, Items: []item{wentOn(domain.SMS, 65, 101)}}}},
		promiseHalfBatch: {Groups: []group{
			{Name: "batch_settled", Count: 1, Items: []item{{Batch: domain.BatchID(testRunID(210)), Channel: domain.Email, Steps: []step{
				{At: second(13), Kind: stepRequested, Detail: answerHeld}, {At: second(98), Kind: stepAsked, Detail: "found"},
			}}}},
			{Name: "person_settled", Count: 100, Items: []item{person(4, domain.Email, domain.Delivered, accepted(13, domain.ResultDelivered, ""))}},
		}},
		promiseAtMostThree: {Groups: []group{
			{Name: "one_message", Count: 288, Items: []item{fine}},
			{Name: "two_messages", Count: 12, Items: []item{person(5, domain.SMS, domain.Delivered,
				step{At: second(6), Kind: stepRequested, Detail: tooLate}, step{At: second(26), Kind: stepAsked, Detail: "unknown"},
				accepted(27, domain.ResultDelivered, ""), accepted(27.1, domain.ResultDelivered, ""))}},
			{Name: "not_hit", Count: 2660, Items: []item{}},
		}},
		promiseGoesOn: {TookMS: 32000, LimitMS: 150000, IsLeaderDead: true, Groups: []group{
			{Name: "in_time", Count: 2, Items: []item{wentOn(domain.SMS, 74, 101), wentOn(domain.Email, 65, 97)}},
		}},
	}
	reasons := map[string]string{promiseConsent: untestedConsentGap, promiseCompletes: untestedNoEvidence}
	for i := range list {
		list[i].conclude(proofs[list[i].Promise], reasons[list[i].Promise])
	}
	r.audit = &audit{Verdicts: list, Received: []received{
		{Channel: domain.SMS, People: [5]int{40, 2948, 12}}, {Channel: domain.Email, People: [5]int{50, 4950}},
	}}
	r.end, r.endedAt = &ending{Status: finished}, second(142.5)
}

func exampleSeries() (playing, waiting, over seriesState) {
	ended := func(id byte, preset, result string, from, to float64) summary {
		return summary{ID: testRunID(id), Preset: preset, Status: finished, Result: result, SeriesID: testRunID(9),
			StartedAt: second(from), EndedAt: new(second(to))}
	}
	base := seriesState{summary: summary{ID: testRunID(9), Preset: presetAll, Status: running, Result: untested, StartedAt: second(-60)},
		ServerTime: second(40), Total: len(presets),
		Runs: []summary{ended(10, "ai_error", kept, -60, -55), ended(11, "ai_broken", untested, -55, -50)}}
	playing, waiting, over = base, base, base
	current := exampleRun(12, "death_in_outage", 40, inOutage)
	current.SeriesID = testRunID(9)
	playing.Runs = append(playing.Runs[:2:2], current.summary)
	playing.Current = &current
	waiting.WaitingFor = errCampaignActive.Code
	over.Status, over.EndedAt = stopped, new(second(40))
	return playing, waiting, over
}

func TestContract_ResponseExamples(t *testing.T) {
	t.Parallel()
	free, blocked := offers(), offers()
	free.IsDockerAvailable, free.GrafanaPort, blocked.GrafanaPort = true, 3000, 3000
	blocked.Blocker = errCampaignActive.Code
	playing, waiting, over := exampleSeries()
	broken := exampleRun(3, "death_in_outage", 200, withEveryResult)
	broken.CampaignID = new(domain.CampaignID(testRunID(103)))
	silent := exampleRun(4, "ai_silence", 45, func(r *run) {
		r.waitingFor = waitCampaign
		r.events = append(r.events, Event{At: second(1), Source: sourceRunner, Kind: eventFaultStarted, Fault: "ai"})
		r.containers = exampleServices(nil)
	})
	examplesByName := map[string]any{
		"meta": free, "meta-blocked": blocked,
		"run-preparing": exampleRun(1, "death_in_outage", -2, func(r *run) { r.zero, r.waitingFor = time.Time{}, waitCampaign }),
		"run-sending":   exampleRun(2, "death_in_outage", 40, inOutage),
		"run-ended":     broken, "run-ai": silent,
		"run-stopped": exampleRun(5, "", 60, func(r *run) {
			r.start.Faults = []Fault{{ID: "f1", Kind: apiDeath, At: 5, Seconds: 60}}
			r.end, r.endedAt = &ending{Status: stopped, Reason: endProviderRestarted}, second(50)
		}),
		"series-playing": playing, "series-waiting": waiting, "series-ended": over,
		"runs":      []listed{{summary: broken.summary}, {summary: over.summary, Total: over.Total, Runs: over.Runs}},
		"conflicts": conflictTable(), "promised": promisedExamples(),
		"outcomes": outcomeNames(),
	}
	for name, example := range examplesByName {
		compare(t, filepath.Join(examples, "responses", name+".json"), example)
	}
	files, err := filepath.Glob(examples + "/responses/*.json")
	if err != nil || len(files) != len(examplesByName) {
		t.Errorf("%d files for %d examples, %v", len(files), len(examplesByName), err)
	}
}

func compare(t *testing.T, file string, example any) {
	t.Helper()
	raw, err := json.Marshal(example, json.Deterministic(true), jsontext.Multiline(true), jsontext.WithIndent("  "))
	if table, isTable := example.(conflictExamples); isTable {
		raw, err = json.Marshal(table, json.Deterministic(true)) // too long for a line per number
	}
	if err != nil {
		t.Fatal(err)
	}
	raw = append(raw, '\n')
	if *update {
		if err := os.WriteFile(file, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(file) //nolint:gosec // a fixed folder of examples
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(raw, bytes.ReplaceAll(want, []byte("\r\n"), []byte("\n"))) {
		t.Errorf("%s has changed; check the web schema, then run this test with -update", file)
	}
}

// conflictExamples holds what the runner says about every pair of faults. The screen has to say the same.
type conflictExamples struct {
	Faults []Fault             `json:"faults"`
	Pairs  map[string][][2]int `json:"pairs"` // by reason
}

func conflictTable() conflictExamples {
	table := conflictExamples{Pairs: map[string][][2]int{}}
	add := func(f Fault) {
		table.Faults = append(table.Faults, f)
	}
	for _, s := range specs {
		channels := s.channels
		if len(channels) == 0 || s.kind == workerDeath {
			channels = []domain.Channel{""}
		}
		for _, at := range []int{0, 30, 60} { // the last one starts when the first one is over
			f := Fault{Kind: s.kind, At: at}
			if s.lasts {
				f.Seconds = minute
			}
			if s.ofAI && at > 0 {
				continue
			}
			for _, channel := range channels {
				f.Channel = channel
				add(f)
			}
			if s.kind == workerDeath {
				for _, f.Moment = range moments {
					for _, f.Channel = range domain.Channels {
						add(f)
					}
				}
			}
		}
	}
	for i, a := range table.Faults {
		for j, b := range table.Faults[:i] {
			if reason := conflict(a, b); reason != "" {
				table.Pairs[reason] = append(table.Pairs[reason], [2]int{j, i})
			}
		}
	}
	return table
}

// outcomeNames are the groups that the screen needs a text for.
func outcomeNames() map[string][]string {
	names := map[string][]string{}
	for promise, list := range outcomes {
		for _, o := range list {
			names[promise] = append(names[promise], o.name)
		}
	}
	return names
}

type promisedExample struct {
	Faults   []Fault   `json:"faults"`
	Promises []verdict `json:"promises"`
}

// promisedExamples tells what runs have to keep. The screen shows it before the run.
func promisedExamples() []promisedExample {
	list := []promisedExample{}
	add := func(faults ...Fault) {
		list = append(list, promisedExample{Faults: append([]Fault{}, faults...), Promises: promised(faults)})
	}
	for _, p := range presets {
		add(p.Faults...)
	}
	death := Fault{ID: "worker", Kind: workerDeath, At: 5, Seconds: minute, Count: 1}
	outage := Fault{ID: "outage", Kind: unavailable, Channel: domain.SMS, At: 5, Seconds: minute}
	closedSMS := Fault{ID: "sms", Kind: refusedCampaign, Channel: domain.SMS, At: 5}
	closedEmail := Fault{ID: "email", Kind: refusedText, Channel: domain.Email}
	add()
	add(death)
	add(outage, closedSMS)
	add(outage, closedEmail)
	add(death, closedSMS)
	add(death, closedSMS, closedEmail)
	add(Fault{ID: "ai", Kind: aiError}, Fault{ID: "api", Kind: apiDeath, Seconds: minute})
	return list
}

// The web tests send exactly these bodies.
func TestContract_RequestExamples(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob(examples + "/requests/*.json")
	if err != nil || len(files) != 3 {
		t.Fatalf("%d examples, %v", len(files), err)
	}
	for _, file := range files {
		raw, err := os.ReadFile(file) //nolint:gosec // a fixed folder of examples
		if err != nil {
			t.Fatal(err)
		}
		var body beginRequest
		if err := json.Unmarshal(raw, &body, json.RejectUnknownMembers(true)); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		if _, err := body.wish(); err != nil {
			t.Errorf("%s: %v", file, err)
		}
	}
}
