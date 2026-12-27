package delivery

import (
	"context"
	"time"

	"go.uber.org/zap"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/obs"
)

// Event is one webhook event. The address in it is dropped on arrival.
type Event struct {
	ID         string
	OccurredAt time.Time
	Result     domain.Result
}

type InboxStore interface {
	// StoreEvents keeps every event once and makes sure a job works on them. It returns how many are new.
	StoreEvents(ctx context.Context, events []Event) (int, error)
}

// Inbox stores what the provider reports. A job applies it later, so the provider gets its answer fast.
type Inbox struct {
	store InboxStore
	log   *zap.Logger
}

func NewInbox(store InboxStore, log *zap.Logger) *Inbox { return &Inbox{store: store, log: log} }

// Receive stores the events of one request. broken is how many others were not usable.
func (i *Inbox) Receive(ctx context.Context, events []Event, broken int) (err error) {
	ctx, span := obs.Start(ctx, "webhook.receive")
	defer func() { obs.End(span, err) }()
	if broken > 0 {
		i.log.Warn("webhook events were not usable", obs.Ctx(ctx), zap.Int("events", broken))
		obs.Count(ctx, obs.WebhookEvents, broken, "kind", "broken")
	}
	if len(events) == 0 {
		return nil
	}
	fresh, err := i.store.StoreEvents(ctx, events)
	if err != nil {
		return err
	}
	for _, e := range events {
		obs.WebhookDelay.Record(ctx, max(0, time.Since(e.OccurredAt).Seconds()))
	}
	obs.Count(ctx, obs.WebhookEvents, fresh, "kind", "new")
	obs.Count(ctx, obs.WebhookEvents, len(events)-fresh, "kind", "duplicate")
	return nil
}
