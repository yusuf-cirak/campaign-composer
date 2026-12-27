// Package campaign shows campaigns and changes them without the AI.
package campaign

import (
	"context"
	"time"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/obs"
)

// Snapshot is everything the screen shows about one campaign, read at one moment.
type Snapshot struct {
	Campaign   domain.Campaign
	Generation *domain.Generation // the running one, or else the last one
	ReadAt     time.Time          // the database's clock
}

// Summary is one line of the history.
type Summary struct {
	ID        domain.CampaignID
	Prompt    string
	Status    domain.CampaignStatus
	CreatedAt time.Time
	Channels  []ChannelTarget
}

// ChannelTarget has no target until the recipients are written.
type ChannelTarget struct {
	Channel domain.Channel
	Target  *int64
}

type Store interface {
	Snapshot(ctx context.Context, id domain.CampaignID) (Snapshot, error)
	Summaries(ctx context.Context, owner domain.OwnerID, limit int) ([]Summary, error)

	Campaign(ctx context.Context, id domain.CampaignID) (domain.Campaign, error)
	// SaveCampaign reports false when the row is no longer in the state it was read in.
	SaveCampaign(ctx context.Context, c domain.Campaign) (bool, error)
	CountAudience(
		ctx context.Context, rule domain.Rule, selected []domain.Channel, includeBlocked bool,
	) (domain.RecipientCounts, error)
}

// Service reads and edits campaigns.
type Service struct{ store Store }

func New(store Store) *Service { return &Service{store: store} }

// Get always reads the database, so a marketer sees their own change.
func (s *Service) Get(ctx context.Context, owner domain.OwnerID, id domain.CampaignID) (_ Snapshot, err error) {
	ctx, span := obs.Start(ctx, "campaign.get", obs.Campaign(id))
	defer func() { obs.End(span, err) }()

	snapshot, err := s.store.Snapshot(ctx, id)
	if err != nil {
		return Snapshot{}, err
	}
	if snapshot.Campaign.OwnerID() != owner {
		return Snapshot{}, domain.ErrNotFound
	}
	return snapshot, nil
}

// List returns the latest campaigns of one visitor.
func (s *Service) List(ctx context.Context, owner domain.OwnerID) (_ []Summary, err error) {
	ctx, span := obs.Start(ctx, "campaign.list")
	defer func() { obs.End(span, err) }()
	const limit = 50
	return s.store.Summaries(ctx, owner, limit)
}
