package domain

import "time"

type DeliveryStatus string

const (
	Pending      DeliveryStatus = "pending"
	Sending      DeliveryStatus = "sending"
	Unknown      DeliveryStatus = "unknown" // no answer from the provider: maybe sent
	ProviderSent DeliveryStatus = "provider_sent"
	Delivered    DeliveryStatus = "delivered"
	Failed       DeliveryStatus = "failed"
	Skipped      DeliveryStatus = "skipped"
	Unconfirmed  DeliveryStatus = "unconfirmed"
)

// OpenStatuses are the states before a final result.
var OpenStatuses = []DeliveryStatus{Pending, Sending, Unknown, ProviderSent}

const (
	// ReasonRetry marks a pending delivery that was tried before.
	ReasonRetry = "retry"
	// ReasonNoResult is the only reason of an unconfirmed delivery.
	ReasonNoResult = "no_result"
)

// SkipReason and FailReason are separate types, so a failure cannot carry a reason for skipping.
type (
	SkipReason string
	FailReason string
)

const (
	ConsentRevoked SkipReason = "consent_revoked"
	RuleMismatch   SkipReason = "rule_mismatch"
	AddressBlocked SkipReason = "address_blocked"
	ChannelStopped SkipReason = "cancelled"

	RecipientRejected  FailReason = "recipient_rejected"
	UnresolvedVariable FailReason = "unresolved_variable"
	Landline           FailReason = "landline"
	InvalidFormat      FailReason = "invalid_format"
	UnknownNumber      FailReason = "unknown_number"
	MailboxNotFound    FailReason = "mailbox_not_found"
	MailboxFull        FailReason = "mailbox_full"
	Unreachable        FailReason = "unreachable"
	ContentRejected    FailReason = "content_rejected"
	UnrecognizedError  FailReason = "unrecognized_error"
	Expired            FailReason = "expired"
	UnknownOutcome     FailReason = "unknown_outcome"
)

// The provider is asked about a message without a result after these times.
const (
	smsFirstCheck     = 5 * time.Minute
	emailFirstCheck   = 15 * time.Minute
	unknownFirstCheck = 10 * time.Second
)

// Delivery is one message to one person. Methods return the next state and change nothing else.
type Delivery struct {
	ID                DeliveryID
	CampaignID        CampaignID
	Channel           Channel
	CustomerID        CustomerID
	Status            DeliveryStatus
	Reason            string
	Attempts          int // accepted by the provider
	AmbiguousAttempts int // unanswered and not found at the provider
	NotFoundAnswers   int // questions about this batch the provider answered with nothing
	NextAttemptAt     *time.Time
	BatchID           *BatchID
	ProviderSentAt    *time.Time
	NextCheckAt       *time.Time
}

func (d Delivery) become(status DeliveryStatus, reason string) Delivery {
	d.Status, d.Reason, d.NextAttemptAt, d.NextCheckAt = status, reason, nil, nil
	return d
}

func (d Delivery) Skipped(reason SkipReason) Delivery { return d.become(Skipped, string(reason)) }
func (d Delivery) Failed(reason FailReason) Delivery  { return d.become(Failed, string(reason)) }

// Ending is one final state for everybody who still waits. SQL writes it, so it does not take the people
// through Go. Like Skipped and Failed, it leaves no next attempt and no next check.
type Ending struct {
	Status DeliveryStatus
	Reason string
}

func AllSkipped(reason SkipReason) Ending { return Ending{Skipped, string(reason)} }
func AllFailed(reason FailReason) Ending  { return Ending{Failed, string(reason)} }

func (d Delivery) claimed(batch BatchID) Delivery {
	d = d.become(Sending, "")
	d.BatchID, d.NotFoundAnswers = &batch, 0
	return d
}

func (d Delivery) accepted(channel Channel, now time.Time) Delivery {
	d = d.become(ProviderSent, "")
	wait := smsFirstCheck
	if channel == Email {
		wait = emailFirstCheck
	}
	d.Attempts++
	d.ProviderSentAt, d.NextCheckAt = &now, new(now.Add(wait))
	return d
}

// isFinal tells whether no result can change the delivery any more.
func (d Delivery) isFinal() bool {
	return d.Status == Delivered || d.Status == Failed || d.Status == Skipped
}

// confirmed counts the attempt when a result arrives before our own note of the acceptance.
func (d Delivery) confirmed(now time.Time) Delivery {
	if d.Status == Sending || d.Status == Unknown {
		d.Attempts++
		d.ProviderSentAt = &now
	}
	return d
}

func (d Delivery) unanswered(now time.Time) Delivery {
	d = d.become(Unknown, "")
	d.NextCheckAt = new(now.Add(unknownFirstCheck))
	return d
}

// returned puts back a person whose message certainly did not go out. No attempt is used up. Nobody
// waits on a channel that has stopped.
func (d Delivery) returned(ch CampaignChannel, now time.Time) Delivery {
	if !ch.IsSending() {
		return d.Skipped(ChannelStopped)
	}
	if d.Attempts+d.AmbiguousAttempts == 0 {
		return d.become(Pending, "")
	}
	d = d.become(Pending, ReasonRetry)
	d.NextAttemptAt = &now
	return d
}

// StatusCount is one counter of a campaign channel.
type StatusCount struct {
	Status DeliveryStatus
	Reason string
	Count  int64
}
