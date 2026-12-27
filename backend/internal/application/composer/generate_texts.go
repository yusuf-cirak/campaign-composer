package composer

import (
	"context"

	"smart-campaign-composer/internal/domain"
)

// GenerateTexts writes all missing texts in one call. With nothing to write it changes nothing.
func (s *Service) GenerateTexts(ctx context.Context, r Request) error {
	return s.start(ctx, r, domain.ContentGeneration, "", func(c *domain.Campaign) (bool, error) {
		return len(c.MissingTexts()) > 0, nil
	})
}
