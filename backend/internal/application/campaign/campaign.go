// Package campaign shows campaigns and changes them without the AI.
package campaign

import (
	"context"

	"go.uber.org/zap"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/obs"
)

type Store interface {
	Campaign(ctx context.Context, id domain.CampaignID) (domain.Campaign, error)
	// SaveCampaign reports false when the row is no longer in the state it was read in.
	SaveCampaign(ctx context.Context, c domain.Campaign) (bool, error)
	// LaunchCampaign also queues the preparation of the recipients.
	LaunchCampaign(ctx context.Context, c domain.Campaign) (bool, error)
	CountAudience(
		ctx context.Context, rule domain.Rule, selected []domain.Channel, includeBlocked bool,
	) (domain.RecipientCounts, error)
}

// Service changes campaigns. It leaves reading to Reader.
type Service struct {
	store  Store
	policy domain.ContentPolicy
	log    *zap.Logger
}

func New(store Store, policy domain.ContentPolicy, log *zap.Logger) *Service {
	return &Service{store: store, policy: policy, log: log}
}

// Change names the campaign a marketer edits and the version they saw.
type Change struct {
	Owner    domain.OwnerID
	Campaign domain.CampaignID
	Version  int64
}

// edit is the shared path of every change without the AI.
func (s *Service) edit(
	ctx context.Context, name string, r Change,
	save func(context.Context, domain.Campaign) (bool, error), change func(context.Context, *domain.Campaign) error,
) (err error) {
	ctx, span := obs.Start(ctx, name, obs.Campaign(r.Campaign))
	defer func() { obs.End(span, err) }()

	c, err := s.editable(ctx, r)
	if err != nil {
		return err
	}
	if err := change(ctx, &c); err != nil {
		return err
	}
	isSaved, err := save(ctx, c)
	if isSaved || err != nil {
		return err
	}
	// Somebody was faster. Nothing is written again; the same checks only find the reason.
	if _, err := s.editable(ctx, r); err != nil {
		return err
	}
	return domain.ErrStaleVersion
}

func (s *Service) editable(ctx context.Context, r Change) (domain.Campaign, error) {
	c, err := s.store.Campaign(ctx, r.Campaign)
	if err != nil {
		return c, err
	}
	if c.OwnerID() != r.Owner {
		return c, domain.ErrNotFound
	}
	return c, c.CheckEditable(r.Version)
}

func (s *Service) recount(ctx context.Context, c *domain.Campaign) error {
	state := c.State()
	counts, err := s.store.CountAudience(ctx, *state.Rule, state.Channels, state.IncludeBlocked)
	if err != nil {
		return err
	}
	c.SetCounts(counts)
	return nil
}
