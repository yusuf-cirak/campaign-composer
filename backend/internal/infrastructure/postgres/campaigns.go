package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/infrastructure/river"
)

const campaignColumns = `id, owner_id, prompt, status, version, generation_id, brief, rule, unsupported,
	unsupported_ack_at, include_blocked, channels, recipient_counts, rejection_reason, failure_stage, failure_code,
	sms_text, email_content, unique_recipient_count, created_at, launched_at, expanded_at, finished_at`

type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func scanCampaign(row pgx.Row, more ...any) (domain.Campaign, error) {
	var s domain.CampaignState
	var sms *string
	err := row.Scan(append([]any{
		&s.ID, &s.OwnerID, &s.Prompt, &s.Status, &s.Version, &s.GenerationID, &s.Brief, &s.Rule, &s.Unsupported,
		&s.UnsupportedAckAt, &s.IncludeBlocked, &s.Channels, &s.Counts, &s.RejectionReason, &s.FailureStage, &s.FailureCode,
		&sms, &s.Email, &s.UniqueRecipients, &s.CreatedAt, &s.LaunchedAt, &s.ExpandedAt, &s.FinishedAt,
	}, more...)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Campaign{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.Campaign{}, fmt.Errorf("reading campaign: %w", err)
	}
	if sms != nil {
		s.SMS = &domain.SMSContent{Text: *sms}
	}
	return domain.RestoreCampaign(s)
}

// Campaign reads one campaign. The caller checks who owns it.
func (db *DB) Campaign(ctx context.Context, id domain.CampaignID) (domain.Campaign, error) {
	return scanCampaign(db.pool.QueryRow(ctx, "SELECT "+campaignColumns+" FROM campaigns WHERE id = $1", id))
}

// saveCampaign is the only write of a campaign. It changes the row only if it still looks the way it was read.
func saveCampaign(ctx context.Context, tx *transaction, c domain.Campaign) (bool, error) {
	s, guard := c.State(), c.Guard()
	var sms *string
	if s.SMS != nil {
		sms = &s.SMS.Text
	}
	tag, err := tx.Exec(ctx, `UPDATE campaigns SET version = version + 1, status = $5, generation_id = $6,
		brief = $7, rule = $8, unsupported = $9, unsupported_ack_at = $10, include_blocked = $11, channels = $12,
		recipient_counts = $13, rejection_reason = $14, failure_stage = $15, failure_code = $16, sms_text = $17,
		email_content = $18, launched_at = $19, unique_recipient_count = $20, expanded_at = $21, finished_at = $22
		WHERE id = $1 AND version = $2 AND status = $3 AND generation_id IS NOT DISTINCT FROM $4`,
		s.ID, guard.Version, guard.Status, guard.GenerationID, s.Status, s.GenerationID,
		s.Brief, s.Rule, s.Unsupported, s.UnsupportedAckAt, s.IncludeBlocked, s.Channels,
		s.Counts, s.RejectionReason, s.FailureStage, s.FailureCode, sms,
		s.Email, s.LaunchedAt, s.UniqueRecipients, s.ExpandedAt, s.FinishedAt)
	if err != nil {
		return false, fmt.Errorf("saving campaign: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// errNoChange rolls a transaction back because a condition no longer held.
var errNoChange = errors.New("postgres: row changed since it was read")

// changed runs steps in one transaction. The first one that reports false undoes all of them.
func (db *DB) changed(ctx context.Context, steps ...func(*transaction) (bool, error)) (bool, error) {
	err := db.inTx(ctx, func(tx *transaction) error {
		for _, step := range steps {
			if isDone, err := step(tx); err != nil {
				return err
			} else if !isDone {
				return errNoChange
			}
		}
		return nil
	})
	if errors.Is(err, errNoChange) {
		return false, nil
	}
	return err == nil, err
}

// CreateCampaign opens the campaign, its first generation and the job together. It reports false when
// the ID is taken.
func (db *DB) CreateCampaign(ctx context.Context, c domain.Campaign, g domain.Generation) (bool, error) {
	return db.changed(ctx, func(tx *transaction) (bool, error) {
		s := c.State()
		tag, err := tx.Exec(ctx, `INSERT INTO campaigns (id, owner_id, prompt, status, generation_id)
			VALUES ($1, $2, $3, $4, $5) ON CONFLICT (id) DO NOTHING`, s.ID, s.OwnerID, s.Prompt, s.Status, s.GenerationID)
		if err != nil {
			return false, fmt.Errorf("creating campaign: %w", err)
		}
		return tag.RowsAffected() == 1, nil
	}, db.queueGeneration(ctx, g))
}

// LaunchCampaign writes the launch and the job that prepares the recipients, or neither.
func (db *DB) LaunchCampaign(ctx context.Context, c domain.Campaign) (bool, error) {
	return db.changed(ctx,
		func(tx *transaction) (bool, error) { return saveCampaign(ctx, tx, c) },
		func(tx *transaction) (bool, error) {
			return true, db.jobs.Insert(ctx, tx, river.PrepareArgs{CampaignID: c.ID()})
		})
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

// SaveCampaign writes a change that needs no job.
func (db *DB) SaveCampaign(ctx context.Context, c domain.Campaign) (bool, error) {
	return db.changed(ctx, func(tx *transaction) (bool, error) { return saveCampaign(ctx, tx, c) })
}

// LockQueuedCampaign implements delivery.Tx. It is the one lock outside the usual order (D55): nobody can
// hold the channels yet, because they do not exist.
func (tx *transaction) LockQueuedCampaign(
	ctx context.Context, id domain.CampaignID,
) (c domain.Campaign, isQueued bool, err error) {
	if tx.reached != 0 {
		tx.broken = fmt.Errorf("%w: the preparation locks its campaign first", errLockOrder)
		return c, false, tx.broken
	}
	c, err = scanCampaign(tx.QueryRow(ctx,
		"SELECT "+campaignColumns+" FROM campaigns WHERE id = $1 AND status = 'queued' FOR NO KEY UPDATE", id))
	if errors.Is(err, domain.ErrNotFound) {
		return c, false, nil
	}
	return c, err == nil, err
}

// LockCampaign implements delivery.Tx.
func (tx *transaction) LockCampaign(ctx context.Context, id domain.CampaignID) (domain.Campaign, error) {
	if err := tx.enter(atCampaigns); err != nil {
		return domain.Campaign{}, err
	}
	delete(tx.closed, id)
	return scanCampaign(tx.QueryRow(ctx, "SELECT "+campaignColumns+" FROM campaigns WHERE id = $1 FOR NO KEY UPDATE", id))
}

// SaveCampaign implements delivery.Tx.
func (tx *transaction) SaveCampaign(ctx context.Context, c domain.Campaign) error {
	if err := tx.enter(atCampaigns); err != nil {
		return err
	}
	delete(tx.closed, c.ID()) // a preparation decides about its campaign without LockCampaign
	isSaved, err := saveCampaign(ctx, tx, c)
	if err == nil && !isSaved {
		return errNoChange
	}
	return err
}
