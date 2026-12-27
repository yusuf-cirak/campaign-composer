package campaign

import (
	"context"

	"smart-campaign-composer/internal/domain"
)

// EditSMS stores a text written by hand. A text that breaks a content rule is stored too: the screen
// shows its problems and the launch stays closed.
func (s *Service) EditSMS(ctx context.Context, r Change, text domain.SMSContent) error {
	if err := text.CheckSize(); err != nil {
		return err
	}
	return s.edit(ctx, "campaign.edit_sms", r, s.store.SaveCampaign, func(_ context.Context, c *domain.Campaign) error {
		c.SetSMS(text)
		return nil
	})
}
