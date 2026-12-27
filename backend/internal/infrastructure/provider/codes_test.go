package provider

import (
	"testing"

	"smart-campaign-composer/internal/domain"
)

func TestCodes_Explain(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		channel domain.Channel
		code    string
		reason  domain.FailReason
		isStop  bool
	}{
		{domain.SMS, "30003", domain.Unreachable, false},
		{domain.SMS, "30005", domain.UnknownNumber, false},
		{domain.SMS, "30006", domain.Landline, false},
		{domain.SMS, "30007", domain.ContentRejected, false},
		{domain.SMS, "21211", domain.InvalidFormat, false},
		{domain.SMS, "21614", domain.InvalidFormat, false},
		{domain.SMS, "21610", "", true},
		{domain.Email, "5.1.1", domain.MailboxNotFound, false},
		{domain.Email, "5.1.3", domain.InvalidFormat, false},
		{domain.Email, "5.2.2", domain.MailboxFull, false},
		{domain.Email, "5.7.1", domain.ContentRejected, false},
		{domain.Email, "30006", domain.UnrecognizedError, false}, // of the other channel
		{domain.Email, "21610", domain.UnrecognizedError, false},
		{domain.SMS, "", domain.UnrecognizedError, false},
		{domain.SMS, "99999", domain.UnrecognizedError, false},
	} {
		if reason, isStop := (Codes{}).Explain(tt.channel, tt.code); reason != tt.reason || isStop != tt.isStop {
			t.Errorf("%s %q: %q, stop %t", tt.channel, tt.code, reason, isStop)
		}
	}
}
