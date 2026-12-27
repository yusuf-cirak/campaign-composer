package domain

import (
	"math/rand/v2"
	"slices"
	"time"
)

const (
	// TurnSize is the most people in one request and, with one request per second, the channel's limit.
	TurnSize = 100
	// retryShare is the part of a turn kept for people who were tried before.
	retryShare = 10
)

// ShareTurn divides a turn between first messages and retries. Places one side leaves go to the other.
func ShareTurn(first, retries []DeliveryID) []DeliveryID {
	retryPlaces := max(retryShare, TurnSize-len(first))
	retries = retries[:min(len(retries), retryPlaces)]
	first = first[:min(len(first), TurnSize-len(retries))]
	return slices.Concat(first, retries)
}

// Recipient is a claimed person with everything the last check needs, as the database sees it now.
type Recipient struct {
	Delivery    Delivery
	IsAllowed   bool
	IsBlocked   bool
	MatchesRule bool
	Address     string
	FirstName   string
	LastName    string
}

// CheckRecipients is the last decision before a message leaves.
func CheckRecipients(people []Recipient, batch BatchID, includeBlocked, isTextReady bool) []Delivery {
	rows := make([]Delivery, len(people))
	for i, p := range people {
		switch {
		case !p.IsAllowed:
			rows[i] = p.Delivery.Skipped(ConsentRevoked)
		case p.IsBlocked && !includeBlocked:
			rows[i] = p.Delivery.Skipped(AddressBlocked)
		case !p.MatchesRule:
			rows[i] = p.Delivery.Skipped(RuleMismatch)
		case !isTextReady:
			rows[i] = p.Delivery.Failed(UnresolvedVariable)
		default:
			rows[i] = p.Delivery.claimed(batch)
		}
	}
	return rows
}

type OutcomeKind string

const (
	NotSent          OutcomeKind = "not_sent" // we gave the request up ourselves
	Accepted         OutcomeKind = "accepted"
	RateLimited      OutcomeKind = "rate_limited"
	Unavailable      OutcomeKind = "unavailable"
	AuthFailed       OutcomeKind = "auth_failed"
	Misconfigured    OutcomeKind = "misconfigured" // the whole request was refused, and we do not know why
	RecipientInvalid OutcomeKind = "recipient_invalid"
	RequestRejected  OutcomeKind = "request_rejected"
	Unanswered       OutcomeKind = "unknown"
)

// Outcome is what the provider said about one request.
type Outcome struct {
	Kind        OutcomeKind
	OperationID string        // only when accepted, and even then not always known
	RetryAfter  time.Duration // zero when the provider named no time
	Refused     []DeliveryID  // only for RecipientInvalid
}

// Interruption stops a channel for all campaigns.
type Interruption struct {
	Reason PauseReason
	// AtLeast is the time the provider asked for, or our fixed one.
	AtLeast time.Duration
	// GrowsBackoff waits longer after every failure in a row.
	GrowsBackoff bool
}

const (
	defaultRetryAfter = 5 * time.Second
	longestBackoff    = time.Minute
	unclearPause      = time.Minute
)

// Wait returns how long the channel stops after so many failures in a row, this one included.
func (i Interruption) Wait(failures int) time.Duration {
	if !i.GrowsBackoff {
		return i.AtLeast
	}
	const highestPower = 6
	backoff := min(time.Second<<min(failures, highestPower), longestBackoff)
	jitter := time.Duration(rand.Int64N(int64(backoff)/4 + 1)) //nolint:gosec // spreads load, guards nothing
	return max(i.AtLeast, backoff+jitter)
}

// TurnResult is everything one answer changes.
type TurnResult struct {
	Rows         []Delivery
	Interruption *Interruption
	Cancel       *CancelReason
	// IsHealthy ends a series of failures.
	IsHealthy bool
}

// CloseTurn decides what the provider's answer means for the people of the batch.
func CloseTurn(ch CampaignChannel, rows []Delivery, o Outcome, now time.Time) TurnResult {
	each := func(change func(Delivery) Delivery) []Delivery {
		changed := make([]Delivery, len(rows))
		for i, d := range rows {
			changed[i] = change(d)
		}
		return changed
	}
	giveBack := func(d Delivery) Delivery { return d.returned(ch, now) }
	switch o.Kind {
	case Accepted:
		return TurnResult{IsHealthy: true, Rows: each(func(d Delivery) Delivery { return d.accepted(ch.state.Channel, now) })}
	case NotSent:
		return TurnResult{Rows: each(giveBack)}
	case RateLimited:
		wait := o.RetryAfter
		if wait == 0 {
			wait = defaultRetryAfter
		}
		return TurnResult{Rows: each(giveBack), Interruption: &Interruption{Reason: PausedRateLimited, AtLeast: wait}}
	case Unavailable:
		return TurnResult{Rows: each(giveBack), Interruption: &Interruption{
			Reason: PausedUnavailable, AtLeast: o.RetryAfter, GrowsBackoff: true,
		}}
	case AuthFailed:
		return TurnResult{Rows: each(giveBack), Interruption: &Interruption{Reason: PausedAuth, AtLeast: unclearPause}}
	case Misconfigured:
		return TurnResult{Rows: each(giveBack), Interruption: &Interruption{Reason: PausedUnavailable, AtLeast: unclearPause}}
	case RecipientInvalid:
		return TurnResult{IsHealthy: true, Rows: each(func(d Delivery) Delivery {
			if slices.Contains(o.Refused, d.ID) {
				return d.Failed(RecipientRejected)
			}
			return giveBack(d)
		})}
	case RequestRejected:
		return TurnResult{
			IsHealthy: true, Cancel: new(CancelledRejected),
			Rows: each(func(d Delivery) Delivery { return d.Skipped(ChannelStopped) }),
		}
	default:
		return TurnResult{Rows: each(func(d Delivery) Delivery { return d.unanswered(now) })}
	}
}
