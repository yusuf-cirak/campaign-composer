package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"go.uber.org/zap"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/infrastructure/river"
	"smart-campaign-composer/internal/obs"
)

// LaunchCampaign writes the launch and the job that prepares the recipients, or neither.
func (db *DB) LaunchCampaign(ctx context.Context, c domain.Campaign) (bool, error) {
	return db.changed(ctx,
		func(tx *transaction) (bool, error) { return saveCampaign(ctx, tx, c) },
		func(tx *transaction) (bool, error) {
			return true, db.jobs.Insert(ctx, tx, river.PrepareArgs{CampaignID: c.ID()})
		})
}

// PrepareRecipients implements delivery.PrepareStore. A second copy of the job waits at the lock and
// then finds the campaign no longer queued.
func (db *DB) PrepareRecipients(ctx context.Context, id domain.CampaignID) ([]domain.CampaignChannel, error) {
	var channels []domain.CampaignChannel
	err := db.inTx(ctx, func(tx *transaction) error {
		c, err := scanCampaign(tx.QueryRow(ctx,
			"SELECT "+campaignColumns+" FROM campaigns WHERE id = $1 AND status = 'queued' FOR NO KEY UPDATE", id))
		if errors.Is(err, domain.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		targets, unique, err := insertDeliveries(ctx, tx, c.State())
		if err != nil {
			return err
		}
		now := time.Now()
		for _, channel := range c.State().Channels {
			channels = append(channels, domain.NewCampaignChannel(id, channel, targets[channel], now))
		}
		if err := startChannels(ctx, tx, channels); err != nil {
			return err
		}
		c.StartSending(unique, channels, now)
		if isSaved, err := saveCampaign(ctx, tx, c); err != nil || !isSaved {
			return errors.Join(err, errNoChange)
		}
		if c.Status() == domain.CampaignCompleted {
			tx.afterCommit(func() { obs.Event(ctx, db.log, "completed", zap.String("reason", "nobody_to_reach")) })
		}
		for _, channel := range channels {
			if channel.IsOpen() {
				if _, err := db.jobs.Wake(ctx, tx, river.SendArgs{Channel: channel.State().Channel}); err != nil {
					return err
				}
			}
		}
		return nil
	})
	return channels, err
}

// insertDeliveries writes the people without moving them through Go. The time windows of the rule start
// at the launch.
func insertDeliveries(
	ctx context.Context, tx *transaction, s domain.CampaignState,
) (targets map[domain.Channel]int64, unique int64, err error) {
	// The deliveries refer to these rows. Their real values follow once the people are counted.
	if _, err := tx.Exec(ctx, `INSERT INTO campaign_channels (campaign_id, channel, status, target_count)
		SELECT $1, unnest($2::text[]), 'sending', 0`, s.ID, s.Channels); err != nil {
		return nil, 0, fmt.Errorf("creating channels: %w", err)
	}
	var args sqlArgs
	matching, err := segment(*s.Rule, *s.LaunchedAt, nil, &args)
	if err != nil {
		return nil, 0, err
	}
	sql := audience(matching) + `, added AS (
	INSERT INTO deliveries (campaign_id, customer_id, channel, status)
	SELECT ` + args.add(s.ID) + `, id, channel, ` + args.add(domain.Pending) + ` FROM people
	WHERE ` + isReached(s.Channels, s.IncludeBlocked, &args) + ` ORDER BY id, channel
	ON CONFLICT DO NOTHING RETURNING customer_id, channel)
SELECT coalesce(channel, ''), count(*), count(DISTINCT customer_id) FROM added GROUP BY GROUPING SETS ((channel), ())`
	rows, err := tx.Query(ctx, sql, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("writing deliveries: %w", err)
	}
	targets = map[domain.Channel]int64{}
	var channel domain.Channel
	var count, people int64
	_, err = pgx.ForEachRow(rows, []any{&channel, &count, &people}, func() error {
		if channel == "" { // the total row
			unique = people
		} else {
			targets[channel] = count
		}
		return nil
	})
	if err != nil {
		return nil, 0, fmt.Errorf("writing deliveries: %w", err)
	}
	return targets, unique, nil
}

func startChannels(ctx context.Context, tx *transaction, channels []domain.CampaignChannel) error {
	for _, channel := range channels {
		s := channel.State()
		if _, err := tx.Exec(ctx, `UPDATE campaign_channels SET status = $3, target_count = $4, finished_at = $5
			WHERE campaign_id = $1 AND channel = $2`, s.CampaignID, s.Channel, s.Status, s.Target, s.FinishedAt); err != nil {
			return fmt.Errorf("starting channel: %w", err)
		}
		if s.Target == 0 {
			continue
		}
		if _, err := tx.Exec(ctx, "INSERT INTO campaign_stats (campaign_id, channel, status, count) VALUES ($1, $2, $3, $4)",
			s.CampaignID, s.Channel, domain.Pending, s.Target); err != nil {
			return fmt.Errorf("starting counters: %w", err)
		}
	}
	return nil
}

// AbandonedPreparations implements delivery.PrepareStore. Launch and job are written together, and a job
// ends after its campaign has moved on, so a queued campaign without an open job is really stuck.
func (db *DB) AbandonedPreparations(ctx context.Context) ([]domain.CampaignID, error) {
	rows, err := db.pool.Query(ctx, `SELECT c.id FROM campaigns c WHERE c.status = 'queued'
		AND NOT EXISTS (SELECT 1 FROM river.river_job j WHERE j.kind = $1 AND j.finalized_at IS NULL
			AND j.args ->> 'campaign_id' = c.id::text)`, river.PrepareArgs{}.Kind())
	if err != nil {
		return nil, fmt.Errorf("finding abandoned preparations: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[domain.CampaignID])
	if err != nil {
		return nil, fmt.Errorf("finding abandoned preparations: %w", err)
	}
	return ids, nil
}
