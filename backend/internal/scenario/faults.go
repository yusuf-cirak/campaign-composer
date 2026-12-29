package scenario

import (
	"regexp"
	"slices"
	"time"

	"smart-campaign-composer/internal/domain"
)

// Kinds of faults. The names of those that the provider makes are its own.
const (
	rateLimited     = "rate_limited"
	unavailable     = "unavailable"
	serverError     = "server_error"
	unreachable     = "unreachable"
	unauthorized    = "unauthorized"
	unclearRefusal  = "unclear_refusal"
	noReply         = "no_reply"
	connectionLost  = "connection_lost"
	tooLate         = "too_late"
	refusedPeople   = "refused_people"
	refusedCampaign = "refused_campaign"
	refusedText     = "refused_text"
	phoneOff        = "phone_off"
	landline        = "landline"
	stopReply       = "stop"
	spam            = "spam"
	unknownError    = "unknown_error"
	webhookLate     = "webhook_late"
	webhookTwice    = "webhook_duplicate"
	webhookShuffled = "webhook_shuffled"
	webhookLost     = "webhook_lost"

	// The runner makes these itself.
	consentClosed = "consent_closed"
	approvedAgain = "approved_again"

	// The gate makes these.
	workerDeath   = "worker_death"
	apiDeath      = "api_death"
	valkeyDeath   = "valkey_death"
	postgresDeath = "postgres_death"

	// The free AI makes these.
	aiError       = "ai_error"
	aiSilence     = "ai_silence"
	aiBroken      = "ai_broken"
	aiWorkerDeath = "ai_worker_death" // while it receives the text
)

const serviceValkey = "valkey"

// Fault is something that goes wrong during a run.
type Fault struct {
	ID      string         `json:"id"`
	Kind    string         `json:"kind"`
	Channel domain.Channel `json:"channel,omitzero"`
	// At counts in seconds from the launch.
	At int `json:"at"`
	// Seconds is how long it lasts. A fault that hits a number of people has none.
	Seconds int `json:"seconds,omitzero"`
	// Count is how many workers die.
	Count int `json:"count,omitzero"`
	// Moment is where in its work the worker dies that serves the channel. Without one the time decides.
	Moment string `json:"moment,omitzero"`
}

func (f Fault) starts(zero time.Time) time.Time { return zero.Add(time.Duration(f.At) * time.Second) }
func (f Fault) ends(zero time.Time) time.Time {
	return f.starts(zero).Add(time.Duration(f.Seconds) * time.Second)
}

// overlaps tells whether both are active at some moment. Without a duration a fault stays until the end.
func (f Fault) overlaps(other Fault) bool {
	startsBeforeEnd := func(a, b Fault) bool { return b.Seconds == 0 || a.At < b.At+b.Seconds }
	return startsBeforeEnd(f, other) && startsBeforeEnd(other, f)
}

// spec is what the runner knows about a kind of fault.
type spec struct {
	kind     string
	title    string           // for people
	channels []domain.Channel // where it may happen; empty when it names no channel
	lasts    bool
	// ofProvider: the provider makes it as a part of the plan.
	ofProvider bool
	// answers: it takes the place of the provider's answer to a request.
	answers bool
	// blocks: nobody is accepted meanwhile.
	blocks bool
	// closes: the channel ends early.
	closes bool
	// losesResults: only a question to the provider finds some results.
	losesResults bool
	// ofAI: it happens while the campaign is written, and nothing is sent.
	ofAI bool
	// service is what the gate kills.
	service  string
	promises []string // judged by faultJudges
}

var (
	onBoth  = domain.Channels[:]
	onSMS   = []domain.Channel{domain.SMS}
	onEmail = []domain.Channel{domain.Email}
)

var specs = []spec{
	{kind: rateLimited, title: "429, yavaşla", channels: onBoth, lasts: true, ofProvider: true, answers: true, blocks: true,
		promises: []string{promiseNobodyFailed, promiseWaitsAsAsked}},
	{kind: unavailable, title: "503, hizmet yok", channels: onBoth, lasts: true, ofProvider: true, answers: true, blocks: true,
		promises: []string{promiseNobodyFailed, promiseResumes}},
	{kind: serverError, title: "500, belirsiz hata", channels: onBoth, lasts: true, ofProvider: true, answers: true, blocks: true,
		promises: []string{promiseNobodyFailed, promiseResumes}},
	{kind: unreachable, title: "Provider'a ulaşılamama", lasts: true, ofProvider: true, blocks: true, losesResults: true,
		promises: []string{promiseNobodyFailed, promiseResumes}},
	{kind: unauthorized, title: "401, anahtar reddi", channels: onBoth, lasts: true, ofProvider: true, answers: true, blocks: true,
		promises: []string{promiseNobodyFailed, promiseWaitsOpenly, promiseResumes}},
	{kind: unclearRefusal, title: "Anlaşılmayan ret", channels: onBoth, lasts: true, ofProvider: true, answers: true, blocks: true,
		promises: []string{promiseNobodyFailed, promiseWaitsOpenly, promiseResumes}},
	{kind: noReply, title: "Alıp yanıt vermeme", channels: onBoth, lasts: true, ofProvider: true, answers: true,
		promises: []string{promiseFoundByAsking}},
	{kind: connectionLost, title: "Kabul edip bağlantıyı koparma", channels: onBoth, lasts: true, ofProvider: true, answers: true,
		promises: []string{promiseFoundByAsking}},
	{kind: tooLate, title: "Çok geç işleme", channels: onBoth, lasts: true, ofProvider: true, answers: true,
		promises: []string{promiseAtMostThree}},
	{kind: refusedPeople, title: "Bazı kişileri reddetme", channels: onBoth, ofProvider: true, answers: true,
		promises: []string{promiseOnlyTheyFail}},
	{kind: refusedCampaign, title: "Kampanyayı reddetme", channels: onBoth, ofProvider: true, answers: true, blocks: true, closes: true,
		promises: []string{promiseOnlyThisChannel}},
	{kind: refusedText, title: "Metnin herkeste reddi", channels: onBoth, ofProvider: true, closes: true,
		promises: []string{promiseOnlyThisChannel}},
	{kind: phoneOff, title: "Telefon kapalı", channels: onSMS, ofProvider: true,
		promises: []string{promiseSpacedRetries}},
	{kind: landline, title: "Sabit hat", channels: onSMS, ofProvider: true,
		promises: []string{promiseNotRepeated}},
	{kind: stopReply, title: "STOP yanıtı", channels: onSMS, ofProvider: true,
		promises: []string{promiseConsentCloses}},
	{kind: spam, title: "Spam şikâyeti", channels: onEmail, ofProvider: true,
		promises: []string{promiseConsentCloses}},
	{kind: unknownError, title: "Tanınmayan hata", channels: onBoth, ofProvider: true,
		promises: []string{promiseWaitsAMinute}},
	{kind: webhookLate, title: "Webhook geç geliyor", channels: onBoth, lasts: true, ofProvider: true,
		promises: []string{promiseCountedOnce}},
	{kind: webhookTwice, title: "Webhook çift geliyor", channels: onBoth, lasts: true, ofProvider: true,
		promises: []string{promiseCountedOnce}},
	{kind: webhookShuffled, title: "Webhook sırasız geliyor", channels: onEmail, lasts: true, ofProvider: true,
		promises: []string{promiseCountedOnce}},
	{kind: webhookLost, title: "Webhook hiç gelmiyor", channels: onBoth, lasts: true, ofProvider: true, losesResults: true,
		promises: []string{promiseResultsFound}},
	{kind: consentClosed, title: "İzin kapanması", channels: onBoth,
		promises: []string{promiseClosingStops}},
	{kind: approvedAgain, title: "Onayın tekrar gelmesi", promises: []string{promiseLaunchedOnce}},
	{kind: workerDeath, title: "worker ölümü", channels: onBoth, lasts: true, service: "worker", promises: []string{promiseGoesOn}},
	{kind: apiDeath, title: "api ölümü", lasts: true, service: "api", promises: []string{promiseMissedFound, promiseNeverStops}},
	{kind: valkeyDeath, title: "Valkey ölümü", lasts: true, service: serviceValkey, promises: []string{promiseNeverStops}},
	{kind: postgresDeath, title: "Postgres ölümü", lasts: true, service: "postgres", promises: []string{promiseGoesOn}},
	{kind: aiError, title: "AI hatası", ofAI: true, promises: []string{promiseErrorShown, promiseRetryWorks}},
	{kind: aiSilence, title: "AI yanıt vermiyor", ofAI: true, promises: []string{promiseErrorShown, promiseNotByItself, promiseRetryWorks}},
	{kind: aiBroken, title: "AI bozuk yanıt", ofAI: true, promises: []string{promiseCorrectedOnce}},
	{kind: aiWorkerDeath, title: "AI yazarken worker ölümü", ofAI: true, service: "worker", promises: []string{promiseWritingAgain}},
}

func specOf(kind string) (spec, bool) {
	i := slices.IndexFunc(specs, func(s spec) bool { return s.kind == kind })
	if i < 0 {
		return spec{}, false
	}
	return specs[i], true
}

func (f Fault) spec() spec {
	s, _ := specOf(f.Kind)
	switch f.Moment {
	case "":
	case momentCancelling:
		s.closes, s.promises = true, []string{promiseCancelStops, promiseGoesOn}
	default:
		s.promises = []string{promiseHalfBatch, promiseGoesOn}
	}
	return s
}

// shares tells whether both happen on one channel. A fault that names none is on both.
func (f Fault) shares(other Fault) bool {
	return f.Channel == "" || other.Channel == "" || f.Channel == other.Channel
}

// hits tells whether the fault is on this channel.
func (f Fault) hits(channel domain.Channel) bool { return f.Channel == "" || f.Channel == channel }

// Reasons why faults cannot be chosen together. The screen shows the same ones.
const (
	conflictSameTwice   = "same_fault_twice"
	conflictUnreachable = "unreachable_with_answer"
	conflictTwoClosers  = "channel_closed_twice"
	conflictLostWebhook = "webhook_lost_with_other"
	conflictTwoDeaths   = "workers_killed_twice"
	conflictNoRequest   = "moment_needs_acceptance"
	conflictNoPostgres  = "moment_needs_postgres"
	conflictTwoAI       = "ai_faults_twice"
	conflictAISending   = "ai_with_sending"
)

// conflict tells why two faults cannot be in one run, or "". It must not matter which one comes first.
func conflict(a, b Fault) string {
	if reason := oneWayConflict(a, b); reason != "" {
		return reason
	}
	return oneWayConflict(b, a)
}

func oneWayConflict(a, b Fault) string {
	startsDuring := Fault{At: b.At, Seconds: 1}.overlaps(a)
	switch {
	case a.spec().ofAI && b.spec().ofAI:
		return conflictTwoAI
	case a.spec().ofAI && (b.spec().service == "" || b.Moment != ""):
		return conflictAISending
	case a.Kind == aiWorkerDeath && b.Kind == workerDeath:
		return conflictTwoDeaths
	case a.Kind == workerDeath && b.Kind == workerDeath && a.overlaps(b):
		return conflictTwoDeaths
	case a.Kind == postgresDeath && b.Moment != "" && startsDuring:
		return conflictNoPostgres
	}
	if !a.shares(b) {
		return ""
	}
	switch {
	case a.Kind == b.Kind && a.overlaps(b):
		return conflictSameTwice
	case a.Kind == unreachable && b.spec().answers && a.overlaps(b):
		return conflictUnreachable
	case a.spec().closes && b.spec().closes:
		return conflictTwoClosers
	case a.Kind == webhookLost && slices.Contains([]string{webhookLate, webhookTwice, webhookShuffled}, b.Kind):
		return conflictLostWebhook
	case a.spec().blocks && (b.Moment == momentAccepted || b.Moment == momentAnswered) && startsDuring:
		return conflictNoRequest
	}
	return ""
}

const (
	mostFaults  = 20
	mostWorkers = 3
	latestAt    = 300 // seconds: the campaign is over by then
)

// durations are the seconds that a fault may last.
var durations = []int{halfMinute, minute, fiveMinutes}

var faultID = regexp.MustCompile(`^[a-z0-9_-]{1,40}$`)

// check refuses faults that nobody could judge.
func check(faults []Fault) error {
	refused := func(code string) error { return &domain.Error{Kind: domain.Unprocessable, Code: code} }
	if len(faults) > mostFaults {
		return refused("too_many_faults")
	}
	seen := map[string]bool{}
	for i, f := range faults {
		s, isKnown := specOf(f.Kind)
		hasChannel := len(s.channels) == 0 && f.Channel == "" || slices.Contains(s.channels, f.Channel)
		hasMoment, hasCount := f.Moment == "", f.Count == 0
		if f.Kind == workerDeath {
			// A moment belongs to the work of one channel.
			hasChannel = (f.Moment == "") == (f.Channel == "") && (f.Channel == "" || hasChannel)
			hasMoment = f.Moment == "" || slices.Contains(moments, f.Moment)
			hasCount = f.Count >= 1 && f.Count <= mostWorkers
		}
		hasDuration := !s.lasts && f.Seconds == 0 || s.lasts && slices.Contains(durations, f.Seconds)
		switch {
		case !faultID.MatchString(f.ID) || seen[f.ID]:
			return domain.ErrInvalidRequest
		case !isKnown:
			return refused("unknown_fault")
		case !hasChannel:
			return refused("fault_not_on_channel")
		case !hasDuration:
			return refused("duration_not_allowed")
		case f.At < 0 || f.At > latestAt || s.ofAI && f.At > 0:
			return refused("start_not_allowed")
		case !hasMoment:
			return refused("moment_not_allowed")
		case !hasCount:
			return refused("count_not_allowed")
		}
		seen[f.ID] = true
		for _, other := range faults[:i] {
			if reason := conflict(f, other); reason != "" {
				return refused(reason)
			}
		}
	}
	return nil
}

// lastEnd is when the last fault is over by the plan. A moment may take a while to come.
func lastEnd(faults []Fault, zero time.Time) time.Time {
	last := zero
	for _, f := range faults {
		end := f.ends(zero)
		if f.Moment != "" {
			end = end.Add(catchTime)
		}
		if end.After(last) {
			last = end
		}
	}
	return last
}

// isClosing tells whether a fault of the run ends this channel early. Nobody expects it to go on then.
func isClosing(faults []Fault, channel domain.Channel) bool {
	return slices.ContainsFunc(faults, func(f Fault) bool { return f.spec().closes && f.hits(channel) })
}

// providerFaults are those the provider makes. One without a duration stays until the plan ends.
func providerFaults(faults []Fault, zero, planEnd time.Time) []providerFault {
	list := []providerFault{}
	for _, f := range faults {
		if kind := holdKinds[f.Moment]; kind != "" {
			list = append(list, providerFault{ID: f.ID, Channel: string(f.Channel), Kind: kind,
				StartsAt: f.starts(zero), EndsAt: f.starts(zero).Add(catchTime)})
			continue
		}
		if !f.spec().ofProvider {
			continue
		}
		end := planEnd
		if f.Seconds > 0 {
			end = f.ends(zero)
		}
		list = append(list, providerFault{ID: f.ID, Channel: string(f.Channel), Kind: f.Kind, StartsAt: f.starts(zero), EndsAt: end})
	}
	return list
}
