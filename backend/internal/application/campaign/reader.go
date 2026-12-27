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
	Channels   []ChannelProgress  // empty until the recipients are written
	ReadAt     time.Time          // the database's clock
}

// ChannelProgress is the sending of one channel.
type ChannelProgress struct {
	Channel   domain.CampaignChannel
	Counts    []domain.StatusCount // without zeros
	Pause     *domain.Pause
	NextRetry *time.Time // when the first person waiting for another try is due
}

// Summary is one line of the history.
type Summary struct {
	ID        domain.CampaignID
	Prompt    string
	Status    domain.CampaignStatus
	CreatedAt time.Time
	Channels  []ChannelTarget
	// FirstAttemptsDone: sending, but only results and retries are left.
	FirstAttemptsDone bool
}

// ChannelTarget has no target until the recipients are written.
type ChannelTarget struct {
	Channel domain.Channel
	Target  *int64
}

type SnapshotStore interface {
	Snapshot(ctx context.Context, id domain.CampaignID) (Snapshot, error)
}

type ReadStore interface {
	SnapshotStore
	Summaries(ctx context.Context, owner domain.OwnerID, limit int) ([]Summary, error)
}

// Reader shows campaigns to their owner.
type Reader struct{ store ReadStore }

func NewReader(store ReadStore) *Reader { return &Reader{store: store} }

// Get always reads the database, so a marketer sees their own change.
func (r *Reader) Get(ctx context.Context, owner domain.OwnerID, id domain.CampaignID) (_ Snapshot, err error) {
	ctx, span := obs.Start(ctx, "campaign.get", obs.Campaign(id))
	defer func() { obs.End(span, err) }()

	snapshot, err := r.store.Snapshot(ctx, id)
	if err != nil {
		return Snapshot{}, err
	}
	if snapshot.Campaign.OwnerID() != owner {
		return Snapshot{}, domain.ErrNotFound
	}
	return snapshot, nil
}

// List returns the latest campaigns of one visitor.
func (r *Reader) List(ctx context.Context, owner domain.OwnerID) (_ []Summary, err error) {
	ctx, span := obs.Start(ctx, "campaign.list")
	defer func() { obs.End(span, err) }()
	const limit = 50
	return r.store.Summaries(ctx, owner, limit)
}
