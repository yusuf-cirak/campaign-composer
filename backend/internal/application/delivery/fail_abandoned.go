package delivery

import (
	"context"

	"go.uber.org/zap"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/obs"
)

// FailAbandoned ends the campaigns whose preparation used up its attempts, even if the worker died in
// the last one.
func (p *Preparer) FailAbandoned(ctx context.Context) error {
	ids, err := p.store.AbandonedPreparations(ctx)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := p.fail(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

func (p *Preparer) fail(ctx context.Context, id domain.CampaignID) (err error) {
	ctx, span := obs.Start(ctx, "delivery.fail_preparation", obs.Campaign(id))
	defer func() { obs.End(span, err) }()

	c, err := p.store.Campaign(ctx, id)
	if err != nil || c.Status() != domain.CampaignQueued {
		return err
	}
	c.FailExpansion()
	isSaved, err := p.store.SaveCampaign(ctx, c)
	if isSaved {
		obs.Event(ctx, p.log, "failed", zap.String("stage", string(domain.ExpansionStage)))
		p.log.Error("campaign failed", obs.Ctx(ctx), zap.String("stage", string(domain.ExpansionStage)))
	}
	return err
}
