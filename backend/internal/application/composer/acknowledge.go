package composer

import (
	"context"
	"time"

	"smart-campaign-composer/internal/domain"
)

// Acknowledge accepts the conditions that were left out. The texts have waited for this.
func (s *Service) Acknowledge(ctx context.Context, r Request) error {
	return s.start(ctx, r, domain.ContentGeneration, "", func(c *domain.Campaign) (bool, error) {
		if !c.NeedsAcknowledgement() {
			return false, nil
		}
		c.AcknowledgeUnsupported(time.Now())
		if len(c.MissingTexts()) > 0 {
			return true, nil
		}
		isSaved, err := s.store.SaveCampaign(ctx, *c)
		if err == nil && !isSaved {
			err = domain.ErrStaleVersion
		}
		return false, err
	})
}
