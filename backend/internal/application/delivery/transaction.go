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
	// LockQueuedCampaign comes first in its transaction, before the channels of the campaign exist. It
	// waits for another preparation and reports false when the campaign has moved on.
	LockQueuedCampaign(ctx context.Context, id domain.CampaignID) (c domain.Campaign, isQueued bool, err error)
	// AddRecipients writes one waiting delivery per person and channel, without moving them through Go. It
	// returns how many there are on each channel, and how many different people.
	AddRecipients(ctx context.Context, c domain.Campaign) (targets map[domain.Channel]int64, unique int64, err error)

	// TakeEvents locks stored webhook events, the oldest first, and marks them as done.
	TakeEvents(ctx context.Context, limit int) ([]domain.WebhookEvent, error)

	// LockChannel returns ErrNotFound for a channel that was never started.
	LockChannel(ctx context.Context, id domain.CampaignID, channel domain.Channel) (domain.CampaignChannel, error)
	// LockChannels returns the channels of a batch and of these people.
	LockChannels(ctx context.Context, batch domain.BatchID, people []domain.DeliveryID) ([]domain.CampaignChannel, error)
	// NoteTurn sends the campaign to the back of the queue.
	NoteTurn(ctx context.Context, id domain.CampaignID, channel domain.Channel) error

	// LockWaiting returns those of the people who still wait.
	LockWaiting(ctx context.Context, people []domain.DeliveryID) ([]domain.Delivery, error)
	// EndWaiting ends at most limit people who wait in the channel, for a first or another attempt, without
	// moving them through Go. It returns how they were counted. SaveChannel has to follow.
	EndWaiting(ctx context.Context, ch domain.CampaignChannel, end domain.Ending, limit int) ([]domain.StatusCount, error)
	// LockBatch returns the people of the batch who are in one of the states.
	LockBatch(ctx context.Context, batch domain.BatchID, states ...domain.DeliveryStatus) ([]domain.Delivery, error)
	// LockReported returns those of the batch and of the people who belong to the channel.
	LockReported(
		ctx context.Context, ch domain.CampaignChannel, batch domain.BatchID, people []domain.DeliveryID,
	) ([]domain.Delivery, error)
	// Recipients reads what the last check needs to know about the people.
	Recipients(ctx context.Context, turn Turn, people []domain.Delivery) ([]domain.Recipient, error)
	SaveDeliveries(ctx context.Context, people []domain.Delivery) error
	// CountBatches counts the people of each batch by status and reason.
	CountBatches(ctx context.Context, batches []domain.BatchID) (map[domain.BatchID][]domain.StatusCount, error)

	// Counters are needed before an open channel is saved.
	Counters(ctx context.Context, ch domain.CampaignChannel) ([]domain.StatusCount, error)
	// SaveChannel has to follow SaveDeliveries. It also writes the counters.
	SaveChannel(ctx context.Context, ch domain.CampaignChannel) error

	// OpenAddresses lifts the blocks of people who got a message.
	OpenAddresses(ctx context.Context, channel domain.Channel, customers []domain.CustomerID) error
	// NoteAddressFaults keeps the permanent errors of one campaign channel and returns those that closed an
	// address now. Two campaigns need two calls: the second has to see what the first one noted.
	NoteAddressFaults(ctx context.Context, faults []domain.AddressBlock) (closed []domain.AddressBlock, err error)
	WithdrawConsents(ctx context.Context, consents []domain.Consent) error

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
	// StartChain adds the job of a chain that has work now, unless one is on its way.
	StartChain(ctx context.Context, channel domain.Channel) error
	// WakeChain adds the job of a chain if somebody waits and none is on its way.
	WakeChain(ctx context.Context, channel domain.Channel) (isWoken bool, err error)
	// ContinueChain is the only end of a send job: it completes the job, then looks who waits, then adds
	// the next job. In another order somebody could be left without a job (ADR 0028).
	ContinueChain(ctx context.Context, job Job, channel domain.Channel) error
}
