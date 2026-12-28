package composer

import (
	"context"
	"slices"

	"go.uber.org/zap"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/obs"
)

// ReleaseOrphans fails the generations whose job is gone, for example after its last attempt crashed. A run
// that may still answer is left alone, because River can close the job of a run that is still going.
// Otherwise the campaign would stay locked for ever. If one of them ends on its own meanwhile, all wait
// for the next run.
func (w *Generator) ReleaseOrphans(ctx context.Context) (err error) {
	held, err := w.store.OrphanGenerations(ctx)
	if err != nil {
		return err
	}
	held = slices.DeleteFunc(held, func(h Held) bool { return !h.Generation.IsActive() || h.Generation.RunLeft(h.ReadAt) > 0 })
	if len(held) == 0 {
		return nil
	}
	ctx, span := obs.Start(ctx, "composer.release")
	defer func() { obs.End(span, err) }()
	for i := range held {
		held[i].Generation.Fail(domain.AIInterrupted)
		held[i].Campaign.Unlock(domain.AIInterrupted)
	}
	isSaved, err := w.store.EndGenerations(ctx, held)
	if err != nil || !isSaved {
		return err
	}
	for _, h := range held {
		job := &generation{Generator: w, campaign: h.Campaign, row: h.Generation}
		ctx := obs.Tag(ctx, obs.Campaign(h.Campaign.ID()), obs.Generation(h.Generation.ID()))
		job.event(ctx, "generation_failed", zap.String("code", string(domain.AIInterrupted)))
	}
	return nil
}
