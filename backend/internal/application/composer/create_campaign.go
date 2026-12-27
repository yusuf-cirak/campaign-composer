package composer

import (
	"context"
	"errors"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/obs"
)

// CreateCampaign opens a campaign. Its ID is the caller's idempotency key, so a repeated request finds
// the same campaign and starts nothing.
func (s *Service) CreateCampaign(ctx context.Context, owner domain.OwnerID, id domain.CampaignID, prompt string) (err error) {
	ctx, span := obs.Start(ctx, "composer.create", obs.Campaign(id))
	defer func() { obs.End(span, err) }()

	if err := domain.CheckLength(prompt, domain.MaxPromptLength); err != nil {
		return err
	}
	if isKnown, err := s.isCreated(ctx, owner, id); isKnown || err != nil {
		return err
	}
	if _, isExample := FindExample(prompt); s.examplesOnly && !isExample {
		return domain.ErrTestModeExampleOnly
	}
	g := domain.NewGeneration(domain.NewGenerationID(), id, domain.RuleGeneration, "")
	isNew, err := s.store.CreateCampaign(ctx, domain.NewCampaign(id, owner, prompt, g.ID()), g)
	if err != nil {
		return err
	}
	if !isNew {
		_, err := s.isCreated(ctx, owner, id)
		return err
	}
	obs.Event(ctx, s.log, "created")
	return nil
}

func (s *Service) isCreated(ctx context.Context, owner domain.OwnerID, id domain.CampaignID) (bool, error) {
	c, err := s.store.Campaign(ctx, id)
	if errors.Is(err, domain.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if c.OwnerID() != owner {
		return false, domain.ErrInvalidKey
	}
	return true, nil
}
