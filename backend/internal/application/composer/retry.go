package composer

import (
	"context"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/obs"
)

// Retry queues the latest generation again if it failed. seenRun is the run the marketer saw fail.
func (s *Service) Retry(
	ctx context.Context, owner domain.OwnerID, campaign domain.CampaignID, id domain.GenerationID, seenRun int,
) (err error) {
	ctx, span := obs.Start(ctx, "composer.retry", obs.Campaign(campaign), obs.Generation(id))
	defer func() { obs.End(span, err) }()

	c, before, after, err := s.prepareRetry(ctx, owner, campaign, id, seenRun)
	if err != nil {
		return err
	}
	if err := s.checkMode(c); err != nil {
		return err
	}
	isStarted, err := s.store.RestartGeneration(ctx, c, before, after)
	if isStarted || err != nil {
		return err
	}
	if _, _, _, err := s.prepareRetry(ctx, owner, campaign, id, seenRun); err != nil {
		return err
	}
	return domain.ErrStaleVersion
}

func (s *Service) prepareRetry(
	ctx context.Context, owner domain.OwnerID, campaign domain.CampaignID, id domain.GenerationID, seenRun int,
) (c domain.Campaign, before, after domain.Generation, err error) {
	if c, err = s.owned(ctx, owner, campaign); err != nil {
		return c, before, after, err
	}
	if before, err = s.store.LatestGeneration(ctx, campaign); err != nil {
		return c, before, after, err
	}
	if err = c.LockForRetry(id); err != nil {
		return c, before, after, err
	}
	if before.ID() != id {
		return c, before, after, domain.ErrStaleVersion // a newer generation has replaced this one
	}
	after = before
	return c, before, after, after.Retry(seenRun)
}
