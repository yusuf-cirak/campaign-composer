package composer

import (
	"context"

	"smart-campaign-composer/internal/domain"
)

// ReviseAudience runs the rule call again with the current rule and an instruction.
func (s *Service) ReviseAudience(ctx context.Context, r Request, instruction string) error {
	return s.revise(ctx, r, domain.AudienceRevision, instruction)
}
