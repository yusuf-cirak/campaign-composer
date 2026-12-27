package campaign

import (
	"context"
	"time"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/obs"
)

// Launch hands the campaign over to the workers. It cannot be taken back.
func (s *Service) Launch(ctx context.Context, r Change) error {
	launch := func(ctx context.Context, c domain.Campaign) (bool, error) {
		isSaved, err := s.store.LaunchCampaign(ctx, c)
		if isSaved {
			obs.Event(ctx, s.log, "launched")
		}
		return isSaved, err
	}
	return s.edit(ctx, "campaign.launch", r, launch, func(_ context.Context, c *domain.Campaign) error {
		return c.Launch(time.Now(), s.policy)
	})
}
