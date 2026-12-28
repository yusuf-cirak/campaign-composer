package scenario

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"smart-campaign-composer/internal/domain"
)

// database reads the application's tables directly: a run must see what happens while api is dead.
type database struct{ pool *pgxpool.Pool }

// databasePatience is shorter than the pause between two reads would feel: Postgres dies during runs,
// and a connection to a killed container hangs.
const databasePatience = 3 * time.Second

func openDatabase(ctx context.Context, url string) (*database, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, errors.New("invalid database url") // pgx's message may hold the password
	}
	const maxConns = 5
	cfg.MaxConns, cfg.ConnConfig.ConnectTimeout = maxConns, databasePatience
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("creating pool: %w", err)
	}
	return &database{pool: pool}, nil
}

// isBusy tells whether a campaign is being prepared or sent, or has a call of the AI running.
func (d *database) isBusy(ctx context.Context) (isBusy bool, err error) {
	ctx, cancel := context.WithTimeout(ctx, databasePatience)
	defer cancel()
	err = d.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM campaigns WHERE status IN ('queued', 'sending'))
		OR EXISTS (SELECT 1 FROM ai_calls WHERE status IN ('queued', 'running'))`).Scan(&isBusy)
	if err != nil {
		return false, fmt.Errorf("looking for running campaigns: %w", err)
	}
	return isBusy, nil
}

// owner reads who started the campaign. It reports false when there is no such campaign.
func (d *database) owner(ctx context.Context, id domain.CampaignID) (owner domain.OwnerID, isFound bool, err error) {
	ctx, cancel := context.WithTimeout(ctx, databasePatience)
	defer cancel()
	var text string
	err = d.pool.QueryRow(ctx, "SELECT owner_id::text FROM campaigns WHERE id = $1", id.String()).Scan(&text)
	if errors.Is(err, pgx.ErrNoRows) {
		return owner, false, nil
	}
	if err == nil {
		err = owner.UnmarshalText([]byte(text))
	}
	if err != nil {
		return owner, false, fmt.Errorf("reading the owner of a campaign: %w", err)
	}
	return owner, true, nil
}

// snapshot is the run's campaign at one moment.
type snapshot struct {
	at       time.Time
	status   domain.CampaignStatus // empty before the campaign exists
	version  int64
	ai       generation // the newest one
	channels []channelNumbers
	// open is the number of people without a final result, and unread the results not applied yet.
	open, unread int
}

type generation struct {
	id     string
	status domain.GenerationStatus
	runs   int
}

func (s snapshot) isLaunched() bool {
	return s.status == domain.CampaignQueued || s.status == domain.CampaignSending || s.status == domain.CampaignCompleted
}

func (s snapshot) isReady() bool {
	return s.status == domain.CampaignReady && s.ai.status == domain.GenerationSucceeded
}

// numbers are the counters of the campaign when they were last read.
type numbers struct {
	ReadAt   time.Time        `json:"read_at"`
	Channels []channelNumbers `json:"channels"`
}

type channelNumbers struct {
	Channel      domain.Channel       `json:"channel"`
	Status       domain.ChannelStatus `json:"status"`
	Target       int64                `json:"target"`
	Counts       counts               `json:"counts"`
	Wait         *wait                `json:"wait"`
	CancelReason *domain.CancelReason `json:"cancel_reason"`
}

// counts always add up to the target.
type counts struct {
	Delivered   int64 `json:"delivered"`
	Awaiting    int64 `json:"awaiting"`
	Pending     int64 `json:"pending"`
	Retry       int64 `json:"retry"`
	Skipped     int64 `json:"skipped"`
	Failed      int64 `json:"failed"`
	Unconfirmed int64 `json:"unconfirmed"`
}

type wait struct {
	Reason domain.PauseReason `json:"reason"`
	Until  time.Time          `json:"until"`
}

// read looks at everything in one round trip.
func (d *database) read(ctx context.Context, id domain.CampaignID) (s snapshot, err error) {
	ctx, cancel := context.WithTimeout(ctx, databasePatience)
	defer cancel()
	batch := &pgx.Batch{}
	batch.Queue(`SELECT now(), c.status, c.version, a.id::text, a.status, a.runs
			FROM campaigns c, LATERAL (SELECT * FROM ai_calls WHERE campaign_id = c.id 
				ORDER BY created_at DESC, id DESC LIMIT 1) a WHERE c.id = $1`, id.String()).
		QueryRow(func(row pgx.Row) error {
			err := row.Scan(&s.at, &s.status, &s.version, &s.ai.id, &s.ai.status, &s.ai.runs)
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			return err
		})
	batch.Queue(`SELECT c.channel, c.status, c.target_count, c.cancel_reason,
			coalesce(sum(s.count) FILTER (WHERE s.status = 'delivered'), 0)::bigint,
			coalesce(sum(s.count) FILTER (WHERE s.status IN ('sending', 'unknown', 'provider_sent')), 0)::bigint,
			coalesce(sum(s.count) FILTER (WHERE s.status = 'pending' AND s.reason = ''), 0)::bigint,
			coalesce(sum(s.count) FILTER (WHERE s.status = 'pending' AND s.reason = 'retry'), 0)::bigint,
			coalesce(sum(s.count) FILTER (WHERE s.status = 'skipped'), 0)::bigint,
			coalesce(sum(s.count) FILTER (WHERE s.status = 'failed'), 0)::bigint,
			coalesce(sum(s.count) FILTER (WHERE s.status = 'unconfirmed'), 0)::bigint,
			p.pause_reason, p.paused_until
		FROM campaign_channels c LEFT JOIN campaign_stats s USING (campaign_id, channel)
			LEFT JOIN channel_state p ON p.channel = c.channel AND p.paused_until > now()
		WHERE c.campaign_id = $1 GROUP BY c.campaign_id, c.channel, p.channel ORDER BY c.channel DESC`, id.String()).
		Query(func(rows pgx.Rows) error {
			for rows.Next() {
				var c channelNumbers
				var reason *domain.PauseReason
				var until *time.Time
				if err := rows.Scan(&c.Channel, &c.Status, &c.Target, &c.CancelReason, &c.Counts.Delivered,
					&c.Counts.Awaiting, &c.Counts.Pending, &c.Counts.Retry, &c.Counts.Skipped, &c.Counts.Failed,
					&c.Counts.Unconfirmed, &reason, &until); err != nil {
					return err
				}
				if reason != nil && until != nil && c.Status == domain.ChannelSending {
					c.Wait = &wait{Reason: *reason, Until: *until}
				}
				s.channels = append(s.channels, c)
			}
			return rows.Err()
		})
	batch.Queue(`SELECT count(*) FILTER (WHERE d.status IN ('pending', 'sending', 'unknown', 'provider_sent')),
			count(*) FILTER (WHERE EXISTS (SELECT 1 FROM webhook_events e WHERE e.delivery_id = d.id AND e.processed_at IS NULL))
		FROM deliveries d WHERE d.campaign_id = $1`, id.String()).
		QueryRow(func(row pgx.Row) error { return row.Scan(&s.open, &s.unread) })
	if err := d.pool.SendBatch(ctx, batch).Close(); err != nil {
		return snapshot{}, fmt.Errorf("reading the campaign of the run: %w", err)
	}
	return s, nil
}
