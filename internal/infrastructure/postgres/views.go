package postgres

import (
	"context"
	"errors"
	"fmt"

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
		return err
	})
	return s, err
}

// Summaries runs no audience query: a draft has no target yet.
func (db *DB) Summaries(ctx context.Context, owner domain.OwnerID, limit int) ([]campaign.Summary, error) {
	rows, err := db.pool.Query(ctx, `SELECT c.id, c.prompt, c.status, c.created_at, c.channels,
		(SELECT target_count FROM campaign_channels WHERE campaign_id = c.id AND channel = 'sms'),
		(SELECT target_count FROM campaign_channels WHERE campaign_id = c.id AND channel = 'email')
		FROM campaigns c WHERE c.owner_id = $1 ORDER BY c.created_at DESC, c.id DESC LIMIT $2`, owner, limit)
	if err != nil {
		return nil, fmt.Errorf("listing campaigns: %w", err)
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (campaign.Summary, error) {
		var s campaign.Summary
		var channels []domain.Channel
		var sms, email *int64
		if err := row.Scan(&s.ID, &s.Prompt, &s.Status, &s.CreatedAt, &channels, &sms, &email); err != nil {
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
