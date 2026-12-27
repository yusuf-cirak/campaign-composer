package composer

import (
	"context"
	"errors"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/obs"
)

// ReleaseOrphans fails the generations whose job is gone, for example after its last attempt crashed.
// Otherwise the campaign would stay locked for ever.
func (w *Generator) ReleaseOrphans(ctx context.Context) error {
	ids, err := w.store.OrphanGenerations(ctx)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := w.release(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

func (w *Generator) release(ctx context.Context, id domain.GenerationID) (err error) {
	g, err := w.store.Generation(ctx, id)
	if err != nil {
		return err
	}
	ctx, span := obs.Start(ctx, "composer.release", obs.Campaign(g.CampaignID()), obs.Generation(id))
	defer func() { obs.End(span, err) }()
	c, err := w.store.Campaign(ctx, g.CampaignID())
	if err != nil || !c.IsLockedBy(id) {
		return err
	}
	job := &generation{Generator: w, campaign: c, row: g}
	if err := job.fail(ctx, domain.AIInterrupted); !errors.Is(err, errNotOurs) {
		return err
	}
	return nil // it ended on its own meanwhile
}
