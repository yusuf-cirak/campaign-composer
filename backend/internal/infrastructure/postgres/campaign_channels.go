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
func (tx *transaction) Counters(
	ctx context.Context, channels ...domain.CampaignChannel,
) (map[delivery.ChannelRef][]domain.StatusCount, error) {
	rows, err := tx.Query(ctx, `SELECT campaign_id, channel, status, reason, count FROM campaign_stats
		WHERE (campaign_id, channel) IN (SELECT * FROM unnest($1::uuid[], $2::text[]))`,
		column(channels, campaignOf), column(channels, channelOf))
	if err != nil {
		return nil, fmt.Errorf("reading counters: %w", err)
	}
	counts := make(map[delivery.ChannelRef][]domain.StatusCount, len(channels))
	var ref delivery.ChannelRef
	var n domain.StatusCount
	if _, err := pgx.ForEachRow(rows, []any{&ref.Campaign, &ref.Channel, &n.Status, &n.Reason, &n.Count}, func() error {
		counts[ref] = append(counts[ref], n)
		return nil
	}); err != nil {
		return nil, fmt.Errorf("reading counters: %w", err)
	}
	return counts, nil
}

func campaignOf(ch domain.CampaignChannel) domain.CampaignID { return ch.State().CampaignID }
func channelOf(ch domain.CampaignChannel) domain.Channel     { return ch.State().Channel }

// SaveChannels implements delivery.Tx.
func (tx *transaction) SaveChannels(ctx context.Context, channels ...domain.CampaignChannel) error {
	if err := tx.enter(atCounters); err != nil {
		return err
	}
	var moves []move
	var changed []domain.CampaignChannel
	for _, ch := range channels {
		if err := tx.checkChannel(ch); err != nil {
			return err
		}
		for _, n := range ch.Moves() {
			moves = append(moves, move{ch.State().CampaignID, ch.State().Channel, n})
		}
		if ch.IsChanged() {
			changed = append(changed, ch)
		}
	}
	if err := moveCounters(ctx, tx, moves); err != nil {
		return err
	}
	if err := writeChannels(ctx, tx, changed); err != nil {
		return err
	}
	for _, ch := range channels {
		delete(tx.unsettled, channelKey{campaignOf(ch), channelOf(ch)})
		if ch.IsChanged() && !ch.IsOpen() {
			tx.closed[campaignOf(ch)] = true
		}
	}
	return nil
}

// checkChannel refuses a channel whose use case forgot a step.
func (tx *transaction) checkChannel(ch domain.CampaignChannel) error {
	s := ch.State()
	if saved := tx.unsettled[channelKey{s.CampaignID, s.Channel}]; saved != ch.Settled() {
		return fmt.Errorf("campaign %s: %s counted %d people, %d were saved", s.CampaignID, s.Channel, ch.Settled(), saved)
	}
	if ch.IsOpen() && !ch.IsCounted() {
		return fmt.Errorf("campaign %s: the counters of %s were not read", s.CampaignID, s.Channel)
	}
	if ch.IsOpen() && ch.IsDone() {
		return fmt.Errorf("campaign %s: %s is done but still open", s.CampaignID, s.Channel)
	}
	return nil
}

// CampaignChannels implements delivery.Tx.
func (tx *transaction) CampaignChannels(ctx context.Context, ids ...domain.CampaignID) ([]domain.CampaignChannel, error) {
	rows, err := tx.Query(ctx, `SELECT campaign_id, channel, status, target_count, cancel_reason, finished_at
		FROM campaign_channels WHERE campaign_id = ANY($1)`, ids)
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

// move is the change of one counter.
type move struct {
	campaign domain.CampaignID
	channel  domain.Channel
	by       domain.StatusCount
}

// moveCounters runs under the lock of the channels, so a missing counter cannot appear in between. A
// counter that would become negative fails the check of the table.
func moveCounters(ctx context.Context, tx *transaction, moves []move) error {
	if len(moves) == 0 {
		return nil
	}
	if _, err := tx.Exec(ctx, `WITH moves AS (SELECT * FROM unnest($1::uuid[], $2::text[], $3::text[], $4::text[], $5::bigint[])
				AS m(campaign_id, channel, status, reason, count)),
			moved AS (UPDATE campaign_stats s SET count = s.count + m.count FROM moves m
				WHERE (s.campaign_id, s.channel, s.status, s.reason) = (m.campaign_id, m.channel, m.status, m.reason)
				RETURNING s.campaign_id, s.channel, s.status, s.reason)
		INSERT INTO campaign_stats (campaign_id, channel, status, reason, count)
		SELECT * FROM moves WHERE (campaign_id, channel, status, reason) NOT IN (SELECT * FROM moved)`,
		column(moves, func(m move) domain.CampaignID { return m.campaign }),
		column(moves, func(m move) domain.Channel { return m.channel }),
		column(moves, func(m move) domain.DeliveryStatus { return m.by.Status }),
		column(moves, func(m move) string { return m.by.Reason }),
		column(moves, func(m move) int64 { return m.by.Count })); err != nil {
		return fmt.Errorf("moving counters: %w", err)
	}
	return nil
}

func writeChannels(ctx context.Context, tx *transaction, channels []domain.CampaignChannel) error {
	if len(channels) == 0 {
		return nil
	}
	if _, err := tx.Exec(ctx, `UPDATE campaign_channels c SET status = n.status, target_count = n.target,
			cancel_reason = n.cancel_reason, finished_at = n.finished_at
		FROM unnest($1::uuid[], $2::text[], $3::text[], $4::bigint[], $5::text[], $6::timestamptz[])
			AS n(campaign_id, channel, status, target, cancel_reason, finished_at)
		WHERE c.campaign_id = n.campaign_id AND c.channel = n.channel`,
		column(channels, campaignOf), column(channels, channelOf),
		column(channels, func(ch domain.CampaignChannel) domain.ChannelStatus { return ch.State().Status }),
		column(channels, func(ch domain.CampaignChannel) int64 { return ch.State().Target }),
		column(channels, func(ch domain.CampaignChannel) *domain.CancelReason { return ch.State().CancelReason }),
		column(channels, func(ch domain.CampaignChannel) *time.Time { return ch.State().FinishedAt })); err != nil {
		return fmt.Errorf("writing channels: %w", err)
	}
	return nil
}
