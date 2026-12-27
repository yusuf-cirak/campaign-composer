package domain

import "time"

// WebhookEvent is one report of the provider. It is stored once, whatever number of times it comes, and
// applied later. The address in it is dropped on arrival.
type WebhookEvent struct {
	ID         string
	OccurredAt time.Time
	Result     Result
}
