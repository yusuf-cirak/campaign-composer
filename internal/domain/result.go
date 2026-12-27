package domain

import (
	"slices"
	"time"
)

type ResultStatus string

const (
	ResultSent        ResultStatus = "sent" // the provider knows the message but not its end
	ResultDelivered   ResultStatus = "delivered"
	ResultUndelivered ResultStatus = "undelivered"
	ResultFailed      ResultStatus = "failed"
	ResultDeferred    ResultStatus = "deferred"
	ResultSpamReport  ResultStatus = "spamreport"
)

// Result is what the provider reports about one message, by webhook or when asked.
type Result struct {
	Delivery DeliveryID
	Batch    BatchID
	Status   ResultStatus
	Code     string // the provider's error code, empty without an error
}

const codeStop = "21610"

// failReasons gives the provider's codes a meaning. Everything else is unrecognized.
var failReasons = map[Channel]map[string]FailReason{
	SMS: {
		"30003": Unreachable, "30005": UnknownNumber, "30006": Landline, "30007": ContentRejected,
		"21211": InvalidFormat, "21614": InvalidFormat,
	},
	Email: {
		"5.1.1": MailboxNotFound, "5.1.3": InvalidFormat, "5.2.2": MailboxFull, "5.7.1": ContentRejected,
	},
}

// IsAddressFault tells whether the address itself is the reason, so the next campaign fails too (D45).
func (r FailReason) IsAddressFault() bool {
	return slices.Contains([]FailReason{Landline, InvalidFormat, UnknownNumber, MailboxNotFound}, r)
}

// NeedsSecondCampaign tells whether one failure is not enough to close the address.
func (r FailReason) NeedsSecondCampaign() bool { return r == UnknownNumber }

// AddressFault is a permanent error of one person's address.
type AddressFault struct {
	CustomerID CustomerID
	Reason     FailReason
	Code       string
}

// ResultEffects is everything a set of results changes in one campaign channel.
type ResultEffects struct {
	Rows        []Delivery // all rows, changed or not
	OptOuts     []CustomerID
	Faults      []AddressFault
	Reached     []CustomerID // a delivery proves that the address works
	Unknown     []Result     // results with a code we do not know
	Applied     int
	NeedsRetry  bool
	FailedBatch []BatchID // batches in which somebody failed now
}

// ApplyResults decides what results mean for the rows they belong to. Results come late, twice and in
// any order, so each one is judged against the state it finds.
func ApplyResults(ch CampaignChannel, rows []Delivery, results []Result, waits []time.Duration, now time.Time) ResultEffects {
	e := ResultEffects{Rows: slices.Clone(rows)}
	position := make(map[DeliveryID]int, len(rows))
	for i, d := range rows {
		position[d.ID] = i
	}
	for _, r := range results {
		if i, ok := position[r.Delivery]; ok {
			e.apply(ch, &e.Rows[i], r, waits, now)
		}
	}
	return e
}

func (e *ResultEffects) apply(ch CampaignChannel, d *Delivery, r Result, waits []time.Duration, now time.Time) {
	// Whoever does not want messages is heard whatever became of the message.
	isStop := r.Code == codeStop && ch.state.Channel == SMS && (r.Status == ResultUndelivered || r.Status == ResultFailed)
	if isStop || r.Status == ResultSpamReport {
		e.OptOuts = append(e.OptOuts, d.CustomerID)
	}
	switch r.Status {
	case ResultSent, ResultDeferred:
		if d.Status == Unknown && *d.BatchID == r.Batch {
			*d = d.accepted(ch.state.Channel, now)
		}
		return
	case ResultSpamReport:
		return
	case ResultDelivered:
		if d.isFinal() {
			return
		}
		*d = d.confirmed(now).become(Delivered, "")
		e.Reached = append(e.Reached, d.CustomerID)
		e.Applied++
		return
	case ResultUndelivered, ResultFailed:
	}
	// A failure counts only for the attempt it belongs to, and only once.
	if d.isFinal() || d.Status == Pending || d.BatchID == nil || *d.BatchID != r.Batch {
		return
	}
	e.Applied++
	if isStop {
		*d = d.confirmed(now).Skipped(ConsentRevoked)
		return
	}
	reason, isKnown := failReasons[ch.state.Channel][r.Code]
	if !isKnown {
		reason = UnrecognizedError
		e.Unknown = append(e.Unknown, r)
	}
	if reason.IsAddressFault() {
		e.Faults = append(e.Faults, AddressFault{CustomerID: d.CustomerID, Reason: reason, Code: r.Code})
	}
	isLate := d.Status == Unconfirmed
	*d = d.confirmed(now)
	if reason == Unreachable && ch.IsSending() && !isLate && d.Attempts <= len(waits) {
		wait := waits[d.Attempts-1]
		*d = d.become(Pending, ReasonRetry)
		d.NextAttemptAt = new(now.Add(wait))
		e.NeedsRetry = true
		return
	}
	*d = d.Failed(reason)
	if !slices.Contains(e.FailedBatch, r.Batch) {
		e.FailedBatch = append(e.FailedBatch, r.Batch)
	}
}

// JudgeBatch reacts to a batch in which everybody failed for the same reason. After the first delivery
// the text is known to be fine, and only the user may stop the channel.
func JudgeBatch(counts []StatusCount, reason FailReason) (cancel *CancelReason, pause *Interruption) {
	isWaiting := false
	for _, c := range counts {
		if c.Status == Delivered && c.Count > 0 {
			return nil, nil
		}
		isWaiting = isWaiting || c.Status == Pending && c.Count > 0
	}
	switch {
	case reason == ContentRejected:
		return new(CancelledContent), nil
	case reason == UnrecognizedError && isWaiting:
		return nil, &Interruption{Reason: PausedUnavailable, AtLeast: unclearPause}
	default:
		return nil, nil
	}
}

const (
	// Messages still without a result after this time stay unconfirmed.
	smsGiveUp    = time.Hour
	emailGiveUp  = 72 * time.Hour
	longestCheck = time.Hour
	askAgain     = 50 * time.Second // due again in the next minute's run
)

// Asked is a message of a batch after the provider was asked about it and its answer was applied.
func (d Delivery) Asked(ch CampaignChannel, isAnswered bool, now time.Time) Delivery {
	switch d.Status {
	case ProviderSent:
		return d.checked(ch.state.Channel, isAnswered, now)
	case Unknown:
		if isAnswered {
			return d.notFound(ch, now)
		}
		return d.unheard(now)
	default:
		return d
	}
}

const (
	questionsUntilLost = 2
	mostResends        = 2
	unknownGiveUp      = time.Hour
)

// notFound is an unclear message the provider does not know. It may only be late, so it is asked about
// twice before the message goes out again.
func (d Delivery) notFound(ch CampaignChannel, now time.Time) Delivery {
	if d.NotFoundAnswers++; d.NotFoundAnswers < questionsUntilLost {
		d.NextCheckAt = new(now.Add(unknownFirstCheck))
		return d
	}
	if d.AmbiguousAttempts++; d.AmbiguousAttempts > mostResends {
		return d.Failed(UnknownOutcome)
	}
	return d.returned(ch, now)
}

// unheard is an unclear message after a question without an answer. Without one it is never sent again.
func (d Delivery) unheard(now time.Time) Delivery {
	sent := d.BatchID.Time()
	end := sent.Add(unknownGiveUp)
	if !now.Before(end) {
		return d.become(Unconfirmed, ReasonNoResult)
	}
	next := now.Add(max(unknownFirstCheck, now.Sub(sent)))
	if next.After(end) {
		next = end
	}
	d.NextCheckAt = &next
	return d
}

// checked is a message without a result after the provider was asked. The time between two answered
// questions doubles; an unanswered one is asked again soon. The last one falls on the moment we give up.
func (d Delivery) checked(channel Channel, isAnswered bool, now time.Time) Delivery {
	first, giveUp := smsFirstCheck, smsGiveUp
	if channel == Email {
		first, giveUp = emailFirstCheck, emailGiveUp
	}
	end := d.ProviderSentAt.Add(giveUp)
	if !now.Before(end) {
		return d.become(Unconfirmed, ReasonNoResult)
	}
	wait := askAgain
	if isAnswered {
		wait = min(now.Sub(*d.ProviderSentAt)+first, longestCheck)
	}
	next := now.Add(wait)
	if next.After(end) {
		next = end
	}
	d.NextCheckAt = &next
	return d
}

// ExpireAfter is how long after the launch people wait for their first or next attempt.
const ExpireAfter = 24 * time.Hour
