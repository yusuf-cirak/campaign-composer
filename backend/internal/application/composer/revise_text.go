package composer

import (
	"context"

	"smart-campaign-composer/internal/domain"
)

// ReviseText rewrites the text of one channel.
func (s *Service) ReviseText(ctx context.Context, r Request, channel domain.Channel, instruction string) error {
	kind := domain.SMSRevision
	if channel == domain.Email {
		kind = domain.EmailRevision
	}
	return s.revise(ctx, r, kind, instruction)
}
