// Package domain holds the rules, states and transitions of campaigns and deliveries.
// It does no I/O and knows nothing about HTTP, SQL or providers.
package domain

import (
	"errors"
	"fmt"
	"time"
	"uuid"
)

// ID is a UUID that cannot be mixed up with the ID of another kind of object.
type ID[T any] uuid.UUID

type (
	campaignTag   struct{}
	generationTag struct{}
	ownerTag      struct{}
	deliveryTag   struct{}
	batchTag      struct{}
)

type (
	CampaignID   = ID[campaignTag]
	GenerationID = ID[generationTag]
	OwnerID      = ID[ownerTag]
	DeliveryID   = ID[deliveryTag]
	BatchID      = ID[batchTag]
)

// CustomerID is assigned by the seed, not by the application.
type CustomerID int64

// NewID returns a time-ordered UUIDv7.
func NewID[T any]() ID[T] { return ID[T](uuid.NewV7()) }

func NewGenerationID() GenerationID { return GenerationID(uuid.NewV7()) }
func NewOwnerID() OwnerID           { return OwnerID(uuid.NewV7()) }
func NewBatchID() BatchID           { return BatchID(uuid.NewV7()) }

// ParseID accepts any UUID version.
func ParseID[T any](s string) (ID[T], error) {
	u, err := uuid.Parse(s)
	if err != nil {
		return ID[T]{}, errors.New("invalid id")
	}
	return ID[T](u), nil
}

// ParseV7 accepts only UUIDv7, which idempotency keys must be.
func ParseV7[T any](s string) (ID[T], error) {
	id, err := ParseID[T](s)
	if err != nil {
		return id, err
	}
	const version, variant = 7, 0b10
	if len(s) != 36 || id[6]>>4 != version || id[8]>>6 != variant {
		return ID[T]{}, errors.New("id is not a uuid v7")
	}
	return id, nil
}

// ParseCampaignID and ParseGenerationID accept only UUIDv7, the version every client creates.
func ParseCampaignID(s string) (CampaignID, error)     { return ParseV7[campaignTag](s) }
func ParseGenerationID(s string) (GenerationID, error) { return ParseV7[generationTag](s) }

func (id ID[T]) String() string { return uuid.UUID(id).String() }

func (id ID[T]) IsZero() bool { return id == ID[T]{} }

func (id ID[T]) MarshalText() ([]byte, error) { return []byte(id.String()), nil }

func (id *ID[T]) UnmarshalText(b []byte) error {
	parsed, err := ParseID[T](string(b))
	if err != nil {
		return err
	}
	*id = parsed
	return nil
}

// Time returns the creation time stored in a UUIDv7.
func (id ID[T]) Time() time.Time {
	var ms int64
	for _, b := range id[:6] {
		ms = ms<<8 | int64(b)
	}
	return time.UnixMilli(ms)
}

// Error is an expected failure. The presentation layer turns Kind into a status code.
type Error struct {
	Kind Kind
	Code string
}

type Kind int

const (
	KindUnknown Kind = iota
	Invalid
	NotFound
	Conflict
	Unprocessable
	TooMany
)

func (e *Error) Error() string { return "domain: " + e.Code }

// IsExpected marks the error as a normal answer rather than a fault.
func (e *Error) IsExpected() bool { return true }

var (
	ErrInvalidRequest       = &Error{Kind: Invalid, Code: "invalid_request"}
	ErrNotFound             = &Error{Kind: NotFound, Code: "not_found"}
	ErrGenerationInProgress = &Error{Kind: Conflict, Code: "generation_in_progress"}
	ErrStaleVersion         = &Error{Kind: Conflict, Code: "stale_version"}
	ErrAlreadyLaunched      = &Error{Kind: Conflict, Code: "already_launched"}
	ErrNotEditable          = &Error{Kind: Conflict, Code: "not_editable"}
	ErrChannelStateChanged  = &Error{Kind: Conflict, Code: "channel_state_changed"}
	ErrInvalidKey           = &Error{Kind: Conflict, Code: "invalid_key"}
	ErrNotLaunchable        = &Error{Kind: Unprocessable, Code: "not_launchable"}
	ErrTooManyStreams       = &Error{Kind: TooMany, Code: "rate_limited"}
	ErrTestModeExampleOnly  = &Error{Kind: Unprocessable, Code: "test_mode_example_only"}
)

// Channel is the way a message travels.
type Channel string

const (
	SMS   Channel = "sms"
	Email Channel = "email"
)

// Channels lists every channel in the order used for locks and screens.
var Channels = [...]Channel{SMS, Email}

func ParseChannel(s string) (Channel, error) {
	switch c := Channel(s); c {
	case SMS, Email:
		return c, nil
	default:
		return "", fmt.Errorf("unknown channel: %w", ErrInvalidRequest)
	}
}
