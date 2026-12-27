// Package domain holds the rules, states and transitions of campaigns and deliveries.
// It does no I/O and knows nothing about HTTP, SQL or providers.
package domain

import (
	"errors"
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
