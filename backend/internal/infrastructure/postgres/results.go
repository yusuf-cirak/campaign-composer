package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/infrastructure/river"
)

// Expire implements delivery.ResultStore.
func (db *DB) Expire(ctx context.Context, launchedBefore time.Time) (int, error) {
	rows, err := db.pool.Query(ctx, `SELECT cc.campaign_id, cc.channel FROM campaign_channels cc JOIN campaigns c ON c.id = cc.campaign_id
		WHERE cc.status = 'sending' AND c.launched_at < $1 AND EXISTS (SELECT 1 FROM deliveries d
			WHERE d.channel = cc.channel AND d.campaign_id = cc.campaign_id AND d.status = 'pending')`, launchedBefore)
	if err != nil {
		return 0, fmt.Errorf("looking for old campaigns: %w", err)
	}
	type target struct {
		Campaign domain.CampaignID
		Channel  domain.Channel
	}
	targets, err := pgx.CollectRows(rows, pgx.RowToStructByPos[target])
	if err != nil {
		return 0, fmt.Errorf("looking for old campaigns: %w", err)
	}
	total := 0
	for _, t := range targets {
		n, err := db.endWaiting(ctx, t.Campaign, t.Channel, func(d domain.Delivery) domain.Delivery { return d.Failed(domain.Expired) })
		if total += n; err != nil {
			return total, err
		}
	}
	return total, nil
}

// CancelChannel implements delivery.CancelStore.
func (db *DB) CancelChannel(ctx context.Context, id domain.CampaignID, channel domain.Channel) error {
	return db.inTx(ctx, func(tx *transaction) error {
		ch, err := lockChannel(ctx, tx, id, channel)
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrChannelStateChanged
		}
		if err != nil {
			return err
		}
		if isChanged, err := ch.CancelByUser(); err != nil || !isChanged {
			return err
		}
		if err := db.writeCancelled(ctx, tx, ch); err != nil {
			return err
		}
		if err := db.closeIfDone(ctx, tx, ch); err != nil {
			return err
		}
		return db.jobs.Insert(ctx, tx, river.CancelArgs{CampaignID: id, Channel: channel})
	})
}

// SkipWaiting implements delivery.CancelStore.
func (db *DB) SkipWaiting(ctx context.Context, id domain.CampaignID, channel domain.Channel) (int, error) {
	return db.endWaiting(ctx, id, channel, func(d domain.Delivery) domain.Delivery { return d.Skipped(domain.ChannelStopped) })
}

// endWaiting changes everybody still waiting in a channel in steps short enough to let others in between.
func (db *DB) endWaiting(
	ctx context.Context, id domain.CampaignID, channel domain.Channel, end func(domain.Delivery) domain.Delivery,
) (total int, err error) {
	const step = 5000
	for {
		n := 0
		err := db.inTx(ctx, func(tx *transaction) error {
			ch, err := lockChannel(ctx, tx, id, channel)
			if err != nil {
				return err
			}
			rows, err := lockDeliveries(ctx, tx, `id IN (SELECT id FROM deliveries
				WHERE channel = $1 AND campaign_id = $2 AND status = 'pending' LIMIT $3)`, channel, id, step)
			if err != nil {
				return err
			}
			n = len(rows)
			after := make([]domain.Delivery, n)
			for i, d := range rows {
				after[i] = end(d)
			}
			return db.settle(ctx, tx, ch, rows, after)
		})
		if total += n; err != nil || n < step {
			return total, err
		}
	}
}
