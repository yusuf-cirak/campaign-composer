package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"smart-campaign-composer/internal/domain"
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

// SaveCampaign writes a change that needs no job.
func (db *DB) SaveCampaign(ctx context.Context, c domain.Campaign) (bool, error) {
	return db.changed(ctx, func(tx *transaction) (bool, error) { return saveCampaign(ctx, tx, c) })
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
	isSaved, err := saveCampaign(ctx, tx, c)
	if err == nil && !isSaved {
		return errNoChange
	}
	return err
}
