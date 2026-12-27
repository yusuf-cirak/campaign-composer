package delivery

import (
	"context"
	"time"

	"smart-campaign-composer/internal/domain"
)

// Transactor runs steps in one transaction: all of them are saved, or none. The steps are a plain
// function, so they cannot reach the store or the provider while the transaction is open.
type Transactor interface {
	Transact(ctx context.Context, steps func(tx Tx) error) error
}

// Tx is what a use case may do inside a transaction. The steps lock in the order of this list (D55); one
// out of order fails, and so does the commit when a step that has to follow is missing.
type Tx interface {
	LockChannel(ctx context.Context, id domain.CampaignID, channel domain.Channel) (domain.CampaignChannel, error)
	// LockChannels returns the channels of a batch.
	LockChannels(ctx context.Context, batch domain.BatchID) ([]domain.CampaignChannel, error)
	// NoteTurn sends the campaign to the back of the queue.
	NoteTurn(ctx context.Context, id domain.CampaignID, channel domain.Channel) error

	// LockWaiting returns those of the people who still wait.
	LockWaiting(ctx context.Context, people []domain.DeliveryID) ([]domain.Delivery, error)
	// LockBatch returns the people of the batch who are in one of the states.
	LockBatch(ctx context.Context, batch domain.BatchID, states ...domain.DeliveryStatus) ([]domain.Delivery, error)
	// Recipients reads what the last check needs to know about the people.
	Recipients(ctx context.Context, turn Turn, people []domain.Delivery) ([]domain.Recipient, error)
	SaveDeliveries(ctx context.Context, people []domain.Delivery) error

	// Counters are needed before an open channel is saved.
	Counters(ctx context.Context, ch domain.CampaignChannel) ([]domain.StatusCount, error)
	// SaveChannel has to follow SaveDeliveries. It also writes the counters.
	SaveChannel(ctx context.Context, ch domain.CampaignChannel) error

	// LockCampaign has to follow when a channel was closed. Read the channels after it.
	LockCampaign(ctx context.Context, id domain.CampaignID) (domain.Campaign, error)
	CampaignChannels(ctx context.Context, id domain.CampaignID) ([]domain.CampaignChannel, error)
	SaveCampaign(ctx context.Context, c domain.Campaign) error

	// LockSendChain also returns the time of the database, read once the lock is held.
	LockSendChain(ctx context.Context, channel domain.Channel) (domain.SendChain, time.Time, error)
	SaveSendChain(ctx context.Context, chain domain.SendChain) error
	// ResetFailures ends a series of failures without reading the chain first.
	ResetFailures(ctx context.Context, channel domain.Channel) error
	SendingCampaigns(ctx context.Context, channel domain.Channel) ([]domain.CampaignID, error)

	// SkipWaitingLater queues the job that skips everybody still waiting in a cancelled channel.
	SkipWaitingLater(ctx context.Context, id domain.CampaignID, channel domain.Channel) error
	// ContinueChain is the only end of a send job: it completes the job, then looks who waits, then adds
	// the next job. In another order somebody could be left without a job (ADR 0028).
	ContinueChain(ctx context.Context, job Job, channel domain.Channel) error
}
