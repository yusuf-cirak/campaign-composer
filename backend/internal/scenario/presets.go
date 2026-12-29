package scenario

import "smart-campaign-composer/internal/domain"

// Preset is a ready-made scenario.
type Preset struct {
	ID string `json:"id"`
	// Seconds is how long the run took when it was measured.
	Seconds int     `json:"seconds"`
	Faults  []Fault `json:"faults"`
}

const (
	halfMinute  = 30
	minute      = 60
	fiveMinutes = 300
)

// presets start early: without faults the texts are out after half a minute, the emails after a whole one.
var presets = []Preset{
	{"ai_error", 5, []Fault{{ID: "ai", Kind: aiError}}},
	{"ai_broken", 5, []Fault{{ID: "ai", Kind: aiBroken}}},
	{"ai_silence", 115, []Fault{{ID: "ai", Kind: aiSilence}}},
	{"ai_worker_death", 151, []Fault{{ID: "ai", Kind: aiWorkerDeath}}},
	{"lost_receipt", 133, []Fault{
		{ID: "valkey", Kind: valkeyDeath, Seconds: minute},
		{ID: "worker", Kind: workerDeath, Channel: domain.Email, Moment: momentAnswered, At: 10, Seconds: minute, Count: 1},
	}},
	{"death_in_outage", 136, []Fault{
		{ID: "outage", Kind: unavailable, Channel: domain.SMS, At: 5, Seconds: minute},
		{ID: "worker", Kind: workerDeath, Channel: domain.Email, Moment: momentAccepted, At: 10, Seconds: minute, Count: 2},
	}},
	{"missed_results", 303, []Fault{{ID: "api", Kind: apiDeath, At: 5, Seconds: fiveMinutes}}},
	{"all_down", 139, []Fault{
		{ID: "postgres", Kind: postgresDeath, At: 10, Seconds: minute},
		{ID: "worker", Kind: workerDeath, At: 12, Seconds: minute, Count: 3},
	}},
	{"interrupted_cancel", 87, []Fault{
		{ID: "worker", Kind: workerDeath, Channel: domain.Email, Moment: momentCancelling, At: 10, Seconds: minute, Count: 1},
	}},
	{"unsteady_provider", 212, []Fault{
		{ID: "limit", Kind: rateLimited, Channel: domain.SMS, At: 5, Seconds: halfMinute},
		{ID: "outage", Kind: unavailable, Channel: domain.SMS, At: 35, Seconds: halfMinute},
		{ID: "error", Kind: serverError, Channel: domain.SMS, At: 95, Seconds: minute}, // a pause lasts up to 75 seconds
	}},
	{"bad_day", 160, []Fault{
		{ID: "limit", Kind: rateLimited, Channel: domain.SMS, At: 5, Seconds: halfMinute},
		{ID: "twice", Kind: webhookTwice, Channel: domain.SMS, Seconds: minute},
		{ID: "shuffled", Kind: webhookShuffled, Channel: domain.Email, Seconds: minute},
		{ID: "worker", Kind: workerDeath, Channel: domain.Email, Moment: momentAccepted, At: 10, Seconds: minute, Count: 2},
		{ID: "valkey", Kind: valkeyDeath, At: 20, Seconds: minute},
	}},
	{"hard_recipients", 127, []Fault{
		{ID: "off", Kind: phoneOff, Channel: domain.SMS},
		{ID: "landline", Kind: landline, Channel: domain.SMS},
		{ID: "stop", Kind: stopReply, Channel: domain.SMS},
		{ID: "refused", Kind: refusedPeople, Channel: domain.SMS, At: 5},
		{ID: "unknown", Kind: unknownError, Channel: domain.Email},
		{ID: "spam", Kind: spam, Channel: domain.Email},
		{ID: "consent", Kind: consentClosed, Channel: domain.Email, At: 10},
	}},
	{"closed_door", 218, []Fault{
		{ID: "unreachable", Kind: unreachable, At: 5, Seconds: halfMinute},
		{ID: "key", Kind: unauthorized, Channel: domain.Email, At: 35, Seconds: minute},
		{ID: "refusal", Kind: unclearRefusal, Channel: domain.Email, At: 95, Seconds: minute}, // the channel looks again after a minute
	}},
	{"silent_provider", 136, []Fault{
		{ID: "silence", Kind: noReply, Channel: domain.SMS, At: 5, Seconds: halfMinute},
		{ID: "lost", Kind: webhookLost, Channel: domain.SMS, Seconds: fiveMinutes},
		{ID: "late", Kind: webhookLate, Channel: domain.Email, Seconds: minute},
	}},
	{"refused_campaign", 57, []Fault{{ID: "refusal", Kind: refusedCampaign, Channel: domain.SMS, At: 5}}},
	{"refused_text", 39, []Fault{{ID: "refusal", Kind: refusedText, Channel: domain.Email}}},
	{"valkey_death", 69, []Fault{{ID: "valkey", Kind: valkeyDeath, At: 5, Seconds: minute}}},
	{"late_request", 75, []Fault{{ID: "late", Kind: tooLate, Channel: domain.SMS, At: 5, Seconds: halfMinute}}},
}
