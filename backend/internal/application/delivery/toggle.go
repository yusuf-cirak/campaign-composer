package delivery

import (
	"context"
	"time"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/obs"
)

type ToggleStore interface {
	// ToggleConsents turns one consent of so many random customers around and plans the way back in
	// the same transaction. A consent that already waits for its way back is left alone.
	ToggleConsents(ctx context.Context, customers int, revertAfter time.Duration) error
	// RevertConsents turns back the consents nobody has written since.
	RevertConsents(ctx context.Context, changes []domain.ConsentChange) error
}

// Toggler changes consents at random during the demo, so the check before each send has work to do.
type Toggler struct{ store ToggleStore }

func NewToggler(store ToggleStore) *Toggler { return &Toggler{store: store} }

func (t *Toggler) Toggle(ctx context.Context) error {
	const customers, revertAfter = 10, 2 * time.Minute
	return t.store.ToggleConsents(ctx, customers, revertAfter)
}

func (t *Toggler) Revert(ctx context.Context, changes []domain.ConsentChange) (err error) {
	ctx, span := obs.Start(ctx, "consent.revert")
	defer func() { obs.End(span, err) }()
	return t.store.RevertConsents(ctx, changes)
}
