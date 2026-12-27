package postgres

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	"go.uber.org/zap"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/obs"
)

// Everything that changes deliveries after the preparation goes through this file (D55): lock the
// channel, read the rows in a separate statement, decide, settle. Settling closes what is finished.

// settle writes the new state of locked rows, moves the counters by exactly what changed and closes the
// channel and the campaign when nothing is left to do.
func (db *DB) settle(ctx context.Context, tx *transaction, ch domain.CampaignChannel, before, after []domain.Delivery) error {
	if err := writeDeliveries(ctx, tx, after); err != nil {
		return err
	}
	if err := moveCounters(ctx, tx, ch.State(), before, after); err != nil {
		return err
	}
	return db.closeIfDone(ctx, tx, ch)
}

type counter struct {
	status domain.DeliveryStatus
	reason string
}

func moveCounters(
	ctx context.Context, tx *transaction, ch domain.CampaignChannelState, before, after []domain.Delivery,
) error {
	change := map[counter]int64{}
	for _, d := range before {
		change[counter{d.Status, d.Reason}]--
	}
	for _, d := range after {
		change[counter{d.Status, d.Reason}]++
	}
	keys := slices.SortedFunc(maps.Keys(change), func(a, b counter) int {
		return cmp.Or(cmp.Compare(a.status, b.status), cmp.Compare(a.reason, b.reason))
	})
	for _, key := range keys {
		sql := `INSERT INTO campaign_stats AS s (campaign_id, channel, status, reason, count) VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (campaign_id, channel, status, reason) DO UPDATE SET count = s.count + excluded.count`
		switch n := change[key]; {
		case n == 0:
			continue
		case n < 0: // an insert would trip over the check that no counter is negative
			sql = `UPDATE campaign_stats SET count = count + $5
				WHERE campaign_id = $1 AND channel = $2 AND status = $3 AND reason = $4`
		}
		if _, err := tx.Exec(ctx, sql, ch.CampaignID, ch.Channel, key.status, key.reason, change[key]); err != nil {
			return fmt.Errorf("moving counters: %w", err)
		}
	}
	return nil
}

// closeIfDone comes last in every transaction that holds the channel's lock. Without the lock the last
// two results would each see the other one as still open.
func (db *DB) closeIfDone(ctx context.Context, tx *transaction, ch domain.CampaignChannel) error {
	counts, err := readCounters(ctx, tx, ch.State())
	if err != nil {
		return err
	}
	now := time.Now()
	if !ch.Close(counts, now) {
		return nil
	}
	if err := writeChannel(ctx, tx, ch); err != nil {
		return err
	}
	s := ch.State()
	ctx = obs.Tag(ctx, obs.Campaign(s.CampaignID))
	if s.Status == domain.ChannelCompleted {
		tx.afterCommit(func() { obs.Event(obs.Tag(ctx, obs.Channel(s.Channel)), db.log, "channel_completed") })
	}
	c, err := scanCampaign(tx.QueryRow(ctx,
		"SELECT "+campaignColumns+" FROM campaigns WHERE id = $1 FOR NO KEY UPDATE", s.CampaignID))
	if err != nil {
		return err
	}
	var isOpen bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM campaign_channels
		WHERE campaign_id = $1 AND status IN ('sending', 'cancelling'))`, s.CampaignID).Scan(&isOpen); err != nil {
		return fmt.Errorf("looking for open channels: %w", err)
	}
	if isOpen {
		return nil
	}
	c.Complete(now)
	if isSaved, err := saveCampaign(ctx, tx, c); err != nil || !isSaved {
		return cmp.Or(err, errNoChange)
	}
	tx.afterCommit(func() { obs.Event(ctx, db.log, "completed") })
	return nil
}

// writeCancelled saves a channel that has just been cancelled. The caller queues the job that skips
// everybody still waiting.
func (db *DB) writeCancelled(ctx context.Context, tx *transaction, ch domain.CampaignChannel) error {
	if err := writeChannel(ctx, tx, ch); err != nil {
		return err
	}
	s := ch.State()
	tx.afterCommit(func() {
		obs.Event(obs.Tag(ctx, obs.Campaign(s.CampaignID), obs.Channel(s.Channel)), db.log, "channel_cancelled",
			zap.String("reason", string(*s.CancelReason)))
		obs.Count(ctx, obs.Cancellations, 1, "channel", string(s.Channel), "reason", string(*s.CancelReason))
	})
	return nil
}
