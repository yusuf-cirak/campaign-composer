package campaign

import (
	"context"

	"smart-campaign-composer/internal/domain"
)

// IncludeBlocked decides whether closed addresses are tried as well.
func (s *Service) IncludeBlocked(ctx context.Context, r Change, include bool) error {
	return s.edit(ctx, "campaign.include_blocked", r, s.store.SaveCampaign, func(ctx context.Context, c *domain.Campaign) error {
		c.SetIncludeBlocked(include)
		return s.recount(ctx, c)
	})
}
