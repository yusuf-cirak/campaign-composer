package campaign

import (
	"context"

	"smart-campaign-composer/internal/domain"
)

// SelectChannels opens and closes channels. It never starts an AI call: the marketer asks for a missing
// text separately.
func (s *Service) SelectChannels(ctx context.Context, r Change, channels []domain.Channel) error {
	return s.edit(ctx, "campaign.select_channels", r, s.store.SaveCampaign, func(ctx context.Context, c *domain.Campaign) error {
		if err := c.SetChannels(channels); err != nil {
			return err
		}
		return s.recount(ctx, c)
	})
}
