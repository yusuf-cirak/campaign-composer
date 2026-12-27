package domain

import (
	"slices"
	"time"
)

// BlockReason is why an address is closed.
type BlockReason string

// AddressBlock is a permanent error of one person's address, noted by the campaign that met it. The row
// also holds the hash of the address, which never leaves the database.
type AddressBlock struct {
	CustomerID   CustomerID
	Channel      Channel
	Reason       FailReason
	ProviderCode string
	CampaignID   CampaignID
	BlockedAt    *time.Time // empty while only the first of two needed errors was seen
	LiftedAt     *time.Time // a later delivery proved that the address works
}

// IsClosed tells whether nothing is sent to the address any more.
func (b AddressBlock) IsClosed() bool { return b.BlockedAt != nil && b.LiftedAt == nil }

// NeedsSecondCampaign tells whether one failure is not enough to close the address.
func (b AddressBlock) NeedsSecondCampaign() bool { return b.Reason == UnknownNumber }

// IsAddressFault tells whether the address itself is the reason, so the next campaign fails too (D45).
func (r FailReason) IsAddressFault() bool {
	return slices.Contains([]FailReason{Landline, InvalidFormat, UnknownNumber, MailboxNotFound}, r)
}
