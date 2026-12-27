package provider

import "smart-campaign-composer/internal/domain"

// Codes knows what the provider's error codes mean. The tables keep the codes themselves, so a code
// learned later also explains events that wait.
type Codes struct{}

const codeStop = "21610" // the person answered an SMS with STOP

var failReasons = map[domain.Channel]map[string]domain.FailReason{
	domain.SMS: {
		"30003": domain.Unreachable, "30005": domain.UnknownNumber, "30006": domain.Landline, "30007": domain.ContentRejected,
		"21211": domain.InvalidFormat, "21614": domain.InvalidFormat,
	},
	domain.Email: {
		"5.1.1": domain.MailboxNotFound, "5.1.3": domain.InvalidFormat, "5.2.2": domain.MailboxFull, "5.7.1": domain.ContentRejected,
	},
}

// Explain implements delivery.Codes.
func (Codes) Explain(channel domain.Channel, code string) (reason domain.FailReason, isStop bool) {
	if channel == domain.SMS && code == codeStop {
		return "", true
	}
	if reason, isKnown := failReasons[channel][code]; isKnown {
		return reason, false
	}
	return domain.UnrecognizedError, false
}
