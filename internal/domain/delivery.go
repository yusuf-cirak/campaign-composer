package domain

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

// ReasonRetry marks a pending delivery that was tried before.
const ReasonRetry = "retry"

// StatusCount is one counter of a campaign channel.
type StatusCount struct {
	Status DeliveryStatus
	Reason string
	Count  int64
}
