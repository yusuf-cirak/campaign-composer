package delivery

import (
	"context"

	"go.uber.org/zap"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/obs"
)

// FailAbandoned ends the campaigns whose preparation used up its attempts, even if the worker died in
// the last one. If one of them changes meanwhile, all wait for the next run.
func (p *Preparer) FailAbandoned(ctx context.Context) (err error) {
	campaigns, err := p.store.AbandonedPreparations(ctx)
	if err != nil || len(campaigns) == 0 {
		return err
	}
	ctx, span := obs.Start(ctx, "delivery.fail_preparation")
	defer func() { obs.End(span, err) }()
	for i := range campaigns {
		campaigns[i].FailExpansion()
	}
	if err := p.store.Transact(ctx, func(tx Tx) error { return tx.SaveCampaigns(ctx, campaigns...) }); err != nil {
		return err
	}
	for _, c := range campaigns {
		ctx := obs.Tag(ctx, obs.Campaign(c.ID()))
		obs.Event(ctx, p.log, "failed", zap.String("stage", string(domain.ExpansionStage)))
		p.log.Error("campaign failed", obs.Ctx(ctx), zap.String("stage", string(domain.ExpansionStage)))
	}
	return nil
}
