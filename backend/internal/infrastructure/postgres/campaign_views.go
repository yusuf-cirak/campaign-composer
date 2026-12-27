package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"smart-campaign-composer/internal/application/campaign"
	"smart-campaign-composer/internal/domain"
)

// Snapshot reads all parts in one transaction that sees a single moment. Separate reads could show
// counts that do not add up to the target.
func (db *DB) Snapshot(ctx context.Context, id domain.CampaignID) (campaign.Snapshot, error) {
	var s campaign.Snapshot
	options := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	err := pgx.BeginTxFunc(ctx, db.pool, options, func(tx pgx.Tx) (err error) {
		s.Campaign, err = scanCampaign(tx.QueryRow(ctx,
			"SELECT "+campaignColumns+", statement_timestamp() FROM campaigns WHERE id = $1", id), &s.ReadAt)
		if err != nil {
			return err
		}
		g, err := latestGeneration(ctx, tx, id)
		if errors.Is(err, domain.ErrNotFound) {
			return nil
		}
		s.Generation = &g
		if err != nil || s.Campaign.State().ExpandedAt == nil {
			return err
		}
		s.Channels, err = channelProgress(ctx, tx, id)
		return err
	})
	return s, err
}

// channelProgress reads the counters and never adds up deliveries. A pause belongs to the whole channel and
// matters only to a campaign that still has somebody waiting.
func channelProgress(ctx context.Context, tx pgx.Tx, id domain.CampaignID) ([]campaign.ChannelProgress, error) {
	rows, err := tx.Query(ctx, `SELECT c.channel, c.status, c.target_count, c.cancel_reason, c.finished_at,
		p.pause_reason, p.paused_until, (SELECT min(d.next_attempt_at) FROM deliveries d
			WHERE d.channel = c.channel AND d.campaign_id = c.campaign_id AND d.status = 'pending'),
		coalesce(s.status, ''), coalesce(s.reason, ''), coalesce(s.count, 0)
		FROM campaign_channels c
		LEFT JOIN channel_state p ON p.channel = c.channel AND p.paused_until > statement_timestamp()
		LEFT JOIN campaign_stats s ON s.campaign_id = c.campaign_id AND s.channel = c.channel AND s.count > 0
		WHERE c.campaign_id = $1 ORDER BY c.channel DESC, s.status, s.reason`, id)
	if err != nil {
		return nil, fmt.Errorf("reading progress: %w", err)
	}
	var list []campaign.ChannelProgress
	state := domain.CampaignChannelState{CampaignID: id}
	var pause *domain.PauseReason
	var until, nextRetry *time.Time
	var count domain.StatusCount
	_, err = pgx.ForEachRow(rows, []any{
		&state.Channel, &state.Status, &state.Target, &state.CancelReason, &state.FinishedAt,
		&pause, &until, &nextRetry, &count.Status, &count.Reason, &count.Count,
	}, func() error {
		if len(list) == 0 || list[len(list)-1].Channel.State().Channel != state.Channel {
			channel, err := domain.RestoreCampaignChannel(state)
			if err != nil {
				return err
			}
			list = append(list, campaign.ChannelProgress{Channel: channel, NextRetry: nextRetry})
			if pause != nil && until != nil {
				list[len(list)-1].Pause = &domain.Pause{Reason: *pause, Until: *until}
			}
		}
		if count.Count > 0 {
			last := &list[len(list)-1]
			last.Counts = append(last.Counts, count)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("reading progress: %w", err)
	}
	return list, nil
}

// Summaries runs no audience query: a draft has no target yet.
func (db *DB) Summaries(ctx context.Context, owner domain.OwnerID, limit int) ([]campaign.Summary, error) {
	rows, err := db.pool.Query(ctx, `SELECT c.id, c.prompt, c.status, c.created_at, c.channels,
		(SELECT target_count FROM campaign_channels WHERE campaign_id = c.id AND channel = 'sms'),
		(SELECT target_count FROM campaign_channels WHERE campaign_id = c.id AND channel = 'email'),
		c.status = 'sending' AND NOT EXISTS (SELECT 1 FROM campaign_stats s
			WHERE s.campaign_id = c.id AND s.status = 'pending' AND s.reason <> 'retry' AND s.count > 0)
		FROM campaigns c WHERE c.owner_id = $1 ORDER BY c.created_at DESC, c.id DESC LIMIT $2`, owner, limit)
	if err != nil {
		return nil, fmt.Errorf("listing campaigns: %w", err)
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (campaign.Summary, error) {
		var s campaign.Summary
		var channels []domain.Channel
		var sms, email *int64
		if err := row.Scan(&s.ID, &s.Prompt, &s.Status, &s.CreatedAt, &channels, &sms, &email, &s.FirstAttemptsDone); err != nil {
			return s, err
		}
		for _, channel := range channels {
			target := sms
			if channel == domain.Email {
				target = email
			}
			s.Channels = append(s.Channels, campaign.ChannelTarget{Channel: channel, Target: target})
		}
		return s, nil
	})
	if err != nil {
		return nil, fmt.Errorf("listing campaigns: %w", err)
	}
	return list, nil
}
