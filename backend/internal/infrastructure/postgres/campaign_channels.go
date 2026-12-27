package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"smart-campaign-composer/internal/application/delivery"
	"smart-campaign-composer/internal/domain"
)

// LockChannel implements delivery.Tx.
func (tx *transaction) LockChannel(
	ctx context.Context, id domain.CampaignID, channel domain.Channel,
) (domain.CampaignChannel, error) {
	if err := tx.enter(atChannels); err != nil {
		return domain.CampaignChannel{}, err
	}
	return lockChannel(ctx, tx, id, channel)
}

// LockChannels implements delivery.Tx.
// They come in the order of their key, which is also the order in which all others lock them.
func (tx *transaction) LockChannels(
	ctx context.Context, batch domain.BatchID, people []domain.DeliveryID,
) ([]domain.CampaignChannel, error) {
	if err := tx.enter(atChannels); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT campaign_id, channel, status, target_count, cancel_reason, finished_at FROM campaign_channels
		WHERE (campaign_id, channel) IN (SELECT campaign_id, channel FROM deliveries WHERE id = ANY($1) OR batch_id = $2)
		ORDER BY campaign_id, channel FOR NO KEY UPDATE`, people, batch)
	if err != nil {
		return nil, fmt.Errorf("locking channels: %w", err)
	}
	return pgx.CollectRows(rows, scanChannel)
}

// NoteTurn implements delivery.Tx.
func (tx *transaction) NoteTurn(ctx context.Context, id domain.CampaignID, channel domain.Channel) error {
	if err := tx.enter(atChannels); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE campaign_channels SET last_served_at = clock_timestamp()
		WHERE campaign_id = $1 AND channel = $2`, id, channel); err != nil {
		return fmt.Errorf("noting the turn: %w", err)
	}
	return nil
}

// Counters implements delivery.Tx. They change only under the lock of the channel.
func (tx *transaction) Counters(ctx context.Context, ch domain.CampaignChannel) ([]domain.StatusCount, error) {
	return readCounters(ctx, tx, ch.State())
}

// SaveChannel implements delivery.Tx.
func (tx *transaction) SaveChannel(ctx context.Context, ch domain.CampaignChannel) error {
	if err := tx.enter(atCounters); err != nil {
		return err
	}
	s := ch.State()
	key := channelKey{s.CampaignID, s.Channel}
	if saved := tx.unsettled[key]; saved != ch.Settled() {
		return fmt.Errorf("campaign %s: %s counted %d people, %d were saved", s.CampaignID, s.Channel, ch.Settled(), saved)
	}
	if ch.IsOpen() && !ch.IsCounted() {
		return fmt.Errorf("campaign %s: the counters of %s were not read", s.CampaignID, s.Channel)
	}
	if ch.IsOpen() && ch.IsDone() {
		return fmt.Errorf("campaign %s: %s is done but still open", s.CampaignID, s.Channel)
	}
	for _, move := range ch.Moves() {
		sql := `INSERT INTO campaign_stats AS s (campaign_id, channel, status, reason, count) VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (campaign_id, channel, status, reason) DO UPDATE SET count = s.count + excluded.count`
		if move.Count < 0 { // an insert would trip over the check that no counter is negative
			sql = `UPDATE campaign_stats SET count = count + $5
				WHERE campaign_id = $1 AND channel = $2 AND status = $3 AND reason = $4`
		}
		if _, err := tx.Exec(ctx, sql, s.CampaignID, s.Channel, move.Status, move.Reason, move.Count); err != nil {
			return fmt.Errorf("moving counters: %w", err)
		}
	}
	delete(tx.unsettled, key)
	if !ch.IsChanged() {
		return nil
	}
	if err := writeChannel(ctx, tx, ch); err != nil {
		return err
	}
	if !ch.IsOpen() {
		tx.closed[s.CampaignID] = true
	}
	return nil
}

// CampaignChannels implements delivery.Tx.
func (tx *transaction) CampaignChannels(ctx context.Context, id domain.CampaignID) ([]domain.CampaignChannel, error) {
	rows, err := tx.Query(ctx, `SELECT campaign_id, channel, status, target_count, cancel_reason, finished_at
		FROM campaign_channels WHERE campaign_id = $1`, id)
	if err != nil {
		return nil, fmt.Errorf("reading channels: %w", err)
	}
	channels, err := pgx.CollectRows(rows, scanChannel)
	if err != nil {
		return nil, fmt.Errorf("reading channels: %w", err)
	}
	return channels, nil
}

// SendingCampaigns implements delivery.Tx.
func (tx *transaction) SendingCampaigns(ctx context.Context, channel domain.Channel) ([]domain.CampaignID, error) {
	rows, err := tx.Query(ctx, "SELECT campaign_id FROM campaign_channels WHERE channel = $1 AND status = 'sending'", channel)
	if err != nil {
		return nil, fmt.Errorf("looking for sending campaigns: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[domain.CampaignID])
	if err != nil {
		return nil, fmt.Errorf("looking for sending campaigns: %w", err)
	}
	return ids, nil
}

// OverdueChannels implements delivery.ResultStore.
func (db *DB) OverdueChannels(ctx context.Context, launchedBefore time.Time) ([]delivery.ChannelRef, error) {
	rows, err := db.pool.Query(ctx, `SELECT cc.campaign_id, cc.channel FROM campaign_channels cc JOIN campaigns c ON c.id = cc.campaign_id
		WHERE cc.status = 'sending' AND c.launched_at < $1 AND EXISTS (SELECT 1 FROM deliveries d
			WHERE d.channel = cc.channel AND d.campaign_id = cc.campaign_id AND d.status = 'pending')`, launchedBefore)
	if err != nil {
		return nil, fmt.Errorf("looking for old campaigns: %w", err)
	}
	channels, err := pgx.CollectRows(rows, pgx.RowToStructByPos[delivery.ChannelRef])
	if err != nil {
		return nil, fmt.Errorf("looking for old campaigns: %w", err)
	}
	return channels, nil
}

func scanChannel(row pgx.CollectableRow) (domain.CampaignChannel, error) {
	s, err := pgx.RowToStructByPos[domain.CampaignChannelState](row)
	if err != nil {
		return domain.CampaignChannel{}, err
	}
	return domain.RestoreCampaignChannel(s)
}

func lockChannel(
	ctx context.Context, tx *transaction, id domain.CampaignID, channel domain.Channel,
) (domain.CampaignChannel, error) {
	s := domain.CampaignChannelState{CampaignID: id, Channel: channel}
	err := tx.QueryRow(ctx, `SELECT status, target_count, cancel_reason, finished_at FROM campaign_channels
		WHERE campaign_id = $1 AND channel = $2 FOR NO KEY UPDATE`, id, channel).
		Scan(&s.Status, &s.Target, &s.CancelReason, &s.FinishedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.CampaignChannel{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.CampaignChannel{}, fmt.Errorf("locking channel: %w", err)
	}
	return domain.RestoreCampaignChannel(s)
}

func readCounters(ctx context.Context, tx *transaction, s domain.CampaignChannelState) ([]domain.StatusCount, error) {
	rows, err := tx.Query(ctx, "SELECT status, reason, count FROM campaign_stats WHERE campaign_id = $1 AND channel = $2",
		s.CampaignID, s.Channel)
	if err != nil {
		return nil, fmt.Errorf("reading counters: %w", err)
	}
	counts, err := pgx.CollectRows(rows, pgx.RowToStructByPos[domain.StatusCount])
	if err != nil {
		return nil, fmt.Errorf("reading counters: %w", err)
	}
	return counts, nil
}

func writeChannel(ctx context.Context, tx *transaction, ch domain.CampaignChannel) error {
	s := ch.State()
	if _, err := tx.Exec(ctx, `UPDATE campaign_channels SET status = $3, target_count = $4, cancel_reason = $5, finished_at = $6
		WHERE campaign_id = $1 AND channel = $2`, s.CampaignID, s.Channel, s.Status, s.Target, s.CancelReason, s.FinishedAt); err != nil {
		return fmt.Errorf("writing channel: %w", err)
	}
	return nil
}
