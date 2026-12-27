package postgres

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"go.uber.org/zap"

	"smart-campaign-composer/internal/application/delivery"
	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/infrastructure/river"
	"smart-campaign-composer/internal/obs"
)

// StoreEvents implements delivery.InboxStore.
func (db *DB) StoreEvents(ctx context.Context, events []domain.WebhookEvent) (int, error) {
	n := len(events)
	ids, deliveries, batches := make([]string, n), make([]domain.DeliveryID, n), make([]domain.BatchID, n)
	statuses, codes, times := make([]string, n), make([]string, n), make([]time.Time, n)
	for i, e := range events {
		ids[i], deliveries[i], batches[i] = e.ID, e.Result.Delivery, e.Result.Batch
		statuses[i], codes[i], times[i] = string(e.Result.Status), e.Result.Code, e.OccurredAt
	}
	fresh := 0
	err := db.inTx(ctx, func(tx *transaction) error {
		// In the order of the key, so two requests with the same events cannot block each other.
		tag, err := tx.Exec(ctx, `INSERT INTO webhook_events (event_id, delivery_id, batch_id, status, error_code, occurred_at)
			SELECT id, delivery, batch, status, nullif(code, ''), at
			FROM unnest($1::text[], $2::uuid[], $3::uuid[], $4::text[], $5::text[], $6::timestamptz[]) AS e(id, delivery, batch, status, code, at)
			ORDER BY id ON CONFLICT DO NOTHING`, ids, deliveries, batches, statuses, codes, times)
		if err != nil {
			return fmt.Errorf("storing webhook events: %w", err)
		}
		if fresh = int(tag.RowsAffected()); fresh == 0 {
			return nil
		}
		return db.jobs.Insert(ctx, tx, river.ProcessWebhooksArgs{})
	})
	return fresh, err
}

// WakeResults implements delivery.ResultStore. An event stored while the job was ending has no job.
func (db *DB) WakeResults(ctx context.Context) error {
	return db.inTx(ctx, func(tx *transaction) error {
		var isWaiting bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM webhook_events WHERE processed_at IS NULL)").Scan(&isWaiting); err != nil {
			return fmt.Errorf("looking for webhook events: %w", err)
		}
		if !isWaiting {
			return nil
		}
		return db.jobs.Insert(ctx, tx, river.ProcessWebhooksArgs{})
	})
}

// ProcessEvents implements delivery.ResultStore.
func (db *DB) ProcessEvents(
	ctx context.Context, limit int, decide delivery.DecideResults,
) (taken int, missing []domain.DeliveryID, err error) {
	err = db.inTx(ctx, func(tx *transaction) error {
		rows, err := tx.Query(ctx, `SELECT event_id, delivery_id, batch_id, status, coalesce(error_code, '') FROM webhook_events
			WHERE processed_at IS NULL ORDER BY received_at LIMIT $1 FOR UPDATE SKIP LOCKED`, limit)
		if err != nil {
			return fmt.Errorf("taking webhook events: %w", err)
		}
		var ids []string
		var results []domain.Result
		var id string
		var r domain.Result
		if _, err := pgx.ForEachRow(rows, []any{&id, &r.Delivery, &r.Batch, &r.Status, &r.Code}, func() error {
			ids, results = append(ids, id), append(results, r)
			return nil
		}); err != nil {
			return fmt.Errorf("taking webhook events: %w", err)
		}
		if taken = len(ids); taken == 0 {
			return nil
		}
		if missing, err = db.applyResults(ctx, tx, domain.BatchID{}, results, decide); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE webhook_events SET processed_at = now() WHERE event_id = ANY($1)", ids); err != nil {
			return fmt.Errorf("closing webhook events: %w", err)
		}
		return nil
	})
	return taken, missing, err
}

// DueBatches implements delivery.ResultStore.
func (db *DB) DueBatches(ctx context.Context, channel domain.Channel, limit int) ([]domain.BatchID, error) {
	return db.batches(ctx, `SELECT batch_id FROM deliveries
		WHERE next_check_at <= statement_timestamp() AND status = 'provider_sent' AND channel = $1
		GROUP BY batch_id ORDER BY min(next_check_at) LIMIT $2`, channel, limit)
}

// UnclearBatches implements delivery.ResultStore.
func (db *DB) UnclearBatches(ctx context.Context, channel domain.Channel, limit int) ([]domain.BatchID, error) {
	return db.batches(ctx, `SELECT batch_id FROM deliveries WHERE status = 'unknown' AND channel = $1
		AND next_check_at <= statement_timestamp() GROUP BY batch_id ORDER BY min(next_check_at) LIMIT $2`, channel, limit)
}

func (db *DB) batches(ctx context.Context, sql string, args ...any) ([]domain.BatchID, error) {
	rows, err := db.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("looking for batches: %w", err)
	}
	list, err := pgx.CollectRows(rows, pgx.RowTo[domain.BatchID])
	if err != nil {
		return nil, fmt.Errorf("looking for batches: %w", err)
	}
	return list, nil
}

// SaveAnswer implements delivery.ResultStore.
func (db *DB) SaveAnswer(
	ctx context.Context, batch domain.BatchID, results []domain.Result, decide delivery.DecideResults,
) error {
	return db.inTx(ctx, func(tx *transaction) error {
		_, err := db.applyResults(ctx, tx, batch, results, decide)
		return err
	})
}

// channelResults is one campaign channel within a transaction that may change several.
type channelResults struct {
	channel domain.CampaignChannel
	before  []domain.Delivery
	effects domain.ResultEffects
}

// applyResults is the only way of a result into the database, from a webhook and from a question. It
// changes several campaigns at once, so every table is finished for all of them before the next (D55).
func (db *DB) applyResults(
	ctx context.Context, tx *transaction, batch domain.BatchID, results []domain.Result, decide delivery.DecideResults,
) (missing []domain.DeliveryID, err error) {
	ids := make([]domain.DeliveryID, len(results))
	unseen := make(map[domain.DeliveryID]bool, len(results))
	for i, r := range results {
		ids[i], unseen[r.Delivery] = r.Delivery, true
	}
	channels, err := lockChannels(ctx, tx, ids, batch)
	if err != nil {
		return nil, err
	}
	all := make([]channelResults, len(channels))
	for i, ch := range channels {
		s := ch.State()
		rows, err := lockDeliveries(ctx, tx, "(id = ANY($1) OR batch_id = $2) AND campaign_id = $3 AND channel = $4",
			ids, batch, s.CampaignID, s.Channel)
		if err != nil {
			return nil, err
		}
		for _, d := range rows {
			delete(unseen, d.ID)
		}
		all[i] = channelResults{channel: ch, before: rows, effects: decide(ch, rows, results)}
	}
	for _, c := range all {
		if err := writeDeliveries(ctx, tx, c.effects.Rows); err != nil {
			return nil, err
		}
	}
	for _, c := range all {
		if err := moveCounters(ctx, tx, c.channel.State(), c.before, c.effects.Rows); err != nil {
			return nil, err
		}
	}
	if err := writeAddresses(ctx, tx, all); err != nil {
		return nil, err
	}
	if err := closeConsents(ctx, tx, all); err != nil {
		return nil, err
	}
	if err := db.closeAndReact(ctx, tx, all); err != nil {
		return nil, err
	}
	return slices.Collect(maps.Keys(unseen)), nil
}

// currentAddress is the hash that a block of customer c on the channel is bound to.
// shortcut: an address changed between the sending and its result gets the block, keep the hash of the
// used address with the delivery once customers can be edited.
const currentAddress = `sha256(convert_to(CASE $2::text WHEN 'sms' THEN c.phone ELSE c.email END, 'UTF8'))`

// writeAddresses closes addresses that failed for good and opens those that work (D45).
// shortcut: two campaigns that fail with 30005 at the very same moment do not see each other, the next
// failure closes the address then.
func writeAddresses(ctx context.Context, tx *transaction, all []channelResults) error {
	for _, c := range all {
		s := c.channel.State()
		if len(c.effects.Reached) > 0 {
			_, err := tx.Exec(ctx, `WITH locked AS (SELECT id FROM address_blocks WHERE customer_id = ANY($1) AND channel = $2
					AND lifted_at IS NULL ORDER BY id FOR NO KEY UPDATE)
				UPDATE address_blocks a SET lifted_at = now() FROM locked WHERE a.id = locked.id`, c.effects.Reached, s.Channel)
			if err != nil {
				return fmt.Errorf("opening addresses: %w", err)
			}
		}
		for _, f := range slices.SortedFunc(slices.Values(c.effects.Faults), func(a, b domain.AddressBlock) int {
			return int(a.CustomerID - b.CustomerID)
		}) {
			block := f
			err := tx.QueryRow(ctx, `INSERT INTO address_blocks (customer_id, channel, address_hash, reason, provider_code, campaign_id, blocked_at)
				SELECT c.id, $2, `+currentAddress+`, $3, $4, $5, CASE WHEN NOT $6 OR EXISTS (SELECT 1 FROM address_blocks a
					WHERE a.customer_id = c.id AND a.channel = $2 AND a.campaign_id <> $5 AND a.reason = $3
						AND a.address_hash = `+currentAddress+` AND a.lifted_at IS NULL) THEN now() END
				FROM customers c WHERE c.id = $1 ON CONFLICT DO NOTHING RETURNING blocked_at`,
				f.CustomerID, f.Channel, f.Reason, f.ProviderCode, f.CampaignID, f.NeedsSecondCampaign()).Scan(&block.BlockedAt)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("closing address: %w", err)
			}
			if block.IsClosed() {
				tx.afterCommit(func() {
					obs.Count(ctx, obs.ClosedAddresses, 1, "channel", string(f.Channel), "reason", string(f.Reason))
				})
			}
		}
	}
	return nil
}

// closeConsents also renews the time of a consent that is closed already, so the toggler cannot open it.
func closeConsents(ctx context.Context, tx *transaction, all []channelResults) error {
	var customers []domain.CustomerID
	var channels []domain.Channel
	for _, c := range all {
		for _, consent := range c.effects.OptOuts {
			customers, channels = append(customers, consent.CustomerID), append(channels, consent.Channel)
		}
	}
	if len(customers) == 0 {
		return nil
	}
	_, err := tx.Exec(ctx, `WITH locked AS (SELECT customer_id, channel FROM customer_consents
			WHERE (customer_id, channel) IN (SELECT * FROM unnest($1::bigint[], $2::text[]))
			ORDER BY customer_id, channel FOR NO KEY UPDATE)
		UPDATE customer_consents k SET allowed = false, updated_at = clock_timestamp()
		FROM locked WHERE k.customer_id = locked.customer_id AND k.channel = locked.channel`, customers, channels)
	if err != nil {
		return fmt.Errorf("closing consents: %w", err)
	}
	return nil
}

// closeAndReact ends what is finished, stops what everybody refused and starts what has to go on.
func (db *DB) closeAndReact(ctx context.Context, tx *transaction, all []channelResults) error {
	pauses := map[domain.Channel]domain.Interruption{}
	wakes := map[domain.Channel]bool{}
	var cancels []river.CancelArgs
	for i := range all {
		c := &all[i]
		s := c.channel.State()
		wakes[s.Channel] = wakes[s.Channel] || c.effects.NeedsRetry
		reason, pause, err := judgeBatches(ctx, tx, c)
		if err != nil {
			return err
		}
		if pause != nil {
			pauses[s.Channel] = *pause
		}
		if reason != nil && c.channel.IsSending() {
			c.channel.Cancel(*reason)
			if err := db.writeCancelled(ctx, tx, c.channel); err != nil {
				return err
			}
			cancels = append(cancels, river.CancelArgs{CampaignID: s.CampaignID, Channel: s.Channel})
		}
		if err := db.closeIfDone(ctx, tx, c.channel); err != nil {
			return err
		}
	}
	for _, channel := range slices.Sorted(maps.Keys(pauses)) {
		if err := db.pauseChannel(ctx, tx, channel, pauses[channel]); err != nil {
			return err
		}
	}
	for _, args := range cancels {
		if err := db.jobs.Insert(ctx, tx, args); err != nil {
			return err
		}
	}
	for _, channel := range slices.Sorted(maps.Keys(wakes)) {
		if !wakes[channel] {
			continue
		}
		if _, err := tx.wakeChain(ctx, channel); err != nil {
			return err
		}
	}
	return nil
}

// judgeBatches looks for a batch that failed as a whole, unless its channel has nothing left to do.
func judgeBatches(
	ctx context.Context, tx *transaction, c *channelResults,
) (cancel *domain.CancelReason, pause *domain.Interruption, err error) {
	if len(c.effects.FailedBatch) == 0 {
		return nil, nil, nil
	}
	counts, err := readCounters(ctx, tx, c.channel.State())
	if err != nil {
		return nil, nil, err
	}
	if ended := c.channel; ended.Close(counts, time.Now()) {
		return nil, nil, nil
	}
	for _, batch := range c.effects.FailedBatch {
		var reason domain.FailReason
		err := tx.QueryRow(ctx, `SELECT min(reason) FROM deliveries WHERE batch_id = $1
			HAVING bool_and(status = 'failed') AND min(reason) = max(reason)`, batch).Scan(&reason)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, nil, fmt.Errorf("judging batch: %w", err)
		}
		cancelled, paused := domain.JudgeBatch(counts, reason)
		if cancelled != nil {
			return cancelled, nil, nil
		}
		if paused != nil {
			pause = paused
		}
	}
	return nil, pause, nil
}

func (db *DB) pauseChannel(ctx context.Context, tx *transaction, channel domain.Channel, why domain.Interruption) error {
	var failures int
	if err := tx.QueryRow(ctx, `UPDATE channel_state SET consecutive_failures = consecutive_failures + 1
		WHERE channel = $1 RETURNING consecutive_failures`, channel).Scan(&failures); err != nil {
		return fmt.Errorf("counting failures: %w", err)
	}
	wait := why.Wait(failures)
	tag, err := tx.Exec(ctx, `UPDATE channel_state SET pause_reason = $2, paused_until = clock_timestamp() + $3::interval
		WHERE channel = $1 AND (paused_until IS NULL OR paused_until < clock_timestamp() + $3::interval)`,
		channel, why.Reason, wait)
	if err != nil {
		return fmt.Errorf("pausing channel: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return nil
	}
	// The pause is part of the story of every campaign that waits for the channel.
	rows, err := tx.Query(ctx, "SELECT campaign_id FROM campaign_channels WHERE channel = $1 AND status = 'sending'", channel)
	if err != nil {
		return fmt.Errorf("looking for paused campaigns: %w", err)
	}
	campaigns, err := pgx.CollectRows(rows, pgx.RowTo[domain.CampaignID])
	if err != nil {
		return fmt.Errorf("looking for paused campaigns: %w", err)
	}
	tx.afterCommit(func() {
		for _, id := range campaigns {
			obs.Event(obs.Tag(ctx, obs.Campaign(id), obs.Channel(channel)), db.log, "channel_paused",
				zap.String("reason", string(why.Reason)), zap.Duration("for", wait))
		}
	})
	return nil
}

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
