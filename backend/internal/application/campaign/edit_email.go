package campaign

import (
	"context"

	"smart-campaign-composer/internal/domain"
)

// EditEmail does the same for the email.
func (s *Service) EditEmail(ctx context.Context, r Change, text domain.EmailContent) error {
	if err := text.CheckSize(); err != nil {
		return err
	}
	return s.edit(ctx, "campaign.edit_email", r, s.store.SaveCampaign, func(_ context.Context, c *domain.Campaign) error {
		c.SetEmail(text)
		return nil
	})
}
