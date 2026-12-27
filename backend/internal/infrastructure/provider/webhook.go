package provider

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"regexp"
	"strconv"
	"time"

	"smart-campaign-composer/internal/application/delivery"
	"smart-campaign-composer/internal/domain"
)

// Headers of a webhook.
const (
	TimestampHeader = "X-Provider-Timestamp"
	SignatureHeader = "X-Provider-Signature"
)

var (
	ErrBadSignature = errors.New("provider: webhook is not signed by the provider or too old")
	ErrBadWebhook   = errors.New("provider: webhook body is not a list")
)

// CheckSignature proves that the provider sent this body within the last five minutes.
func CheckSignature(secret, timestamp, signature string, body []byte, now time.Time) error {
	const longest = 5 * time.Minute
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp + "."))
	mac.Write(body)
	given, err := hex.DecodeString(signature)
	if err != nil || !hmac.Equal(given, mac.Sum(nil)) {
		return ErrBadSignature
	}
	seconds, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil || now.Sub(time.Unix(seconds, 0)).Abs() > longest {
		return ErrBadSignature
	}
	return nil
}

// ParseWebhook reads the events it understands and counts the others. Its errors never quote the body,
// which holds addresses.
func ParseWebhook(body []byte) (events []delivery.Event, broken int, err error) {
	var raw []jsontext.Value
	if err := json.Unmarshal(body, &raw); err != nil || raw == nil {
		return nil, 0, ErrBadWebhook
	}
	for _, one := range raw {
		if e, ok := parseEvent(one); ok {
			events = append(events, e)
		} else {
			broken++
		}
	}
	return events, broken, nil
}

var (
	eventIDPattern = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,100}$`)
	codePattern    = regexp.MustCompile(`^[A-Za-z0-9._-]{0,20}$`)
)

func parseEvent(raw jsontext.Value) (delivery.Event, bool) {
	var e struct {
		EventID    string    `json:"event_id"`
		OccurredAt time.Time `json:"occurred_at"`
		statusItem
	}
	if err := json.Unmarshal(raw, &e); err != nil {
		return delivery.Event{}, false
	}
	result, err := e.result()
	if err != nil || result.Status == domain.ResultSent || !eventIDPattern.MatchString(e.EventID) || e.OccurredAt.IsZero() {
		return delivery.Event{}, false
	}
	return delivery.Event{ID: e.EventID, OccurredAt: e.OccurredAt, Result: result}, true
}

// statusItem is what a webhook event and a line of a query answer have in common.
type statusItem struct {
	Status    string  `json:"status"`
	ErrorCode *string `json:"error_code"`
	Tags      tags    `json:"tags"`
}

var errBadItem = errors.New("provider: result without a usable status or tag")

func (s statusItem) result() (r domain.Result, err error) {
	if err := r.Delivery.UnmarshalText([]byte(s.Tags.DeliveryID)); err != nil {
		return r, errBadItem
	}
	if err := r.Batch.UnmarshalText([]byte(s.Tags.BatchID)); err != nil {
		return r, errBadItem
	}
	if s.ErrorCode != nil {
		r.Code = *s.ErrorCode
	}
	if !codePattern.MatchString(r.Code) {
		return r, errBadItem
	}
	switch status := domain.ResultStatus(s.Status); status {
	case domain.ResultDelivered, domain.ResultUndelivered, domain.ResultFailed, domain.ResultDeferred, domain.ResultSpamReport:
		r.Status = status
	case domain.ResultSent, "queued":
		r.Status = domain.ResultSent
	default:
		return r, errBadItem
	}
	return r, nil
}
