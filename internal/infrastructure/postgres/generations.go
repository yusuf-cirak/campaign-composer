package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"smart-campaign-composer/internal/application/composer"
	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/infrastructure/river"
)

const generationColumns = `id, campaign_id, kind, coalesce(instruction, ''), status, runs, retry_base, raw_response,
	corrected, coalesce(error, '')`

func scanGeneration(row pgx.Row) (domain.Generation, error) {
	var s domain.GenerationState
	err := row.Scan(&s.ID, &s.CampaignID, &s.Kind, &s.Instruction, &s.Status, &s.Runs, &s.RetryBase, &s.RawResponse,
		&s.IsCorrected, &s.Failure)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Generation{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.Generation{}, fmt.Errorf("reading generation: %w", err)
	}
	return domain.RestoreGeneration(s)
}

func (db *DB) Generation(ctx context.Context, id domain.GenerationID) (domain.Generation, error) {
	return scanGeneration(db.pool.QueryRow(ctx, "SELECT "+generationColumns+" FROM ai_calls WHERE id = $1", id))
}

// LatestGeneration is the one the screen shows: the running one, or else the last one.
func (db *DB) LatestGeneration(ctx context.Context, id domain.CampaignID) (domain.Generation, error) {
	return latestGeneration(ctx, db.pool, id)
}

func latestGeneration(ctx context.Context, q rowQuerier, id domain.CampaignID) (domain.Generation, error) {
	return scanGeneration(q.QueryRow(ctx, "SELECT "+generationColumns+` FROM ai_calls WHERE campaign_id = $1
		ORDER BY created_at DESC, id DESC LIMIT 1`, id))
}

// CreateCampaign opens the campaign, its first generation and the job together. It reports false when
// the ID is taken.
func (db *DB) CreateCampaign(ctx context.Context, c domain.Campaign, g domain.Generation) (bool, error) {
	return db.changed(ctx, func(tx pgx.Tx) (bool, error) {
		s := c.State()
		tag, err := tx.Exec(ctx, `INSERT INTO campaigns (id, owner_id, prompt, status, generation_id)
			VALUES ($1, $2, $3, $4, $5) ON CONFLICT (id) DO NOTHING`, s.ID, s.OwnerID, s.Prompt, s.Status, s.GenerationID)
		if err != nil {
			return false, fmt.Errorf("creating campaign: %w", err)
		}
		return tag.RowsAffected() == 1, nil
	}, db.queueGeneration(ctx, g))
}

// StartGeneration locks the campaign with a new generation and queues it.
func (db *DB) StartGeneration(ctx context.Context, c domain.Campaign, g domain.Generation) (bool, error) {
	return db.changed(ctx,
		func(tx pgx.Tx) (bool, error) { return saveCampaign(ctx, tx, c) },
		db.queueGeneration(ctx, g))
}

func (db *DB) queueGeneration(ctx context.Context, g domain.Generation) func(pgx.Tx) (bool, error) {
	return func(tx pgx.Tx) (bool, error) {
		s := g.State()
		// clock_timestamp keeps the order of a generation that follows another one in the same second.
		tag, err := tx.Exec(ctx, `INSERT INTO ai_calls (id, campaign_id, kind, instruction, status, created_at)
			VALUES ($1, $2, $3, nullif($4, ''), $5, clock_timestamp()) ON CONFLICT (id) DO NOTHING`,
			s.ID, s.CampaignID, s.Kind, s.Instruction, s.Status)
		if err != nil {
			return false, fmt.Errorf("creating generation: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return false, nil
		}
		return true, db.jobs.Insert(ctx, tx, river.GenerateArgs{GenerationID: s.ID})
	}
}

// RestartGeneration queues a failed generation again.
func (db *DB) RestartGeneration(
	ctx context.Context, c domain.Campaign, before, after domain.Generation,
) (bool, error) {
	return db.changed(ctx,
		func(tx pgx.Tx) (bool, error) { return saveCampaign(ctx, tx, c) },
		func(tx pgx.Tx) (bool, error) { return saveGeneration(ctx, tx, before, after, composer.Usage{}) },
		func(tx pgx.Tx) (bool, error) {
			return true, db.jobs.Insert(ctx, tx, river.GenerateArgs{GenerationID: after.ID()})
		})
}

// SaveProgress stores a running generation.
func (db *DB) SaveProgress(
	ctx context.Context, before, after domain.Generation, used composer.Usage,
) (bool, error) {
	return db.changed(ctx, func(tx pgx.Tx) (bool, error) { return saveGeneration(ctx, tx, before, after, used) })
}

// saveGeneration requires the run number and the state that were read. A run that froze and woke up
// late therefore changes nothing.
func saveGeneration(ctx context.Context, tx pgx.Tx, before, after domain.Generation, used composer.Usage) (bool, error) {
	was, s := before.State(), after.State()
	tag, err := tx.Exec(ctx, `UPDATE ai_calls SET status = $5, runs = $6, retry_base = $7, raw_response = $8,
		corrected = $9, error = nullif($10, ''), model = coalesce(nullif($11, ''), model),
		input_tokens = input_tokens + $12, output_tokens = output_tokens + $13, cost_usd = cost_usd + $14::float8::numeric
		WHERE id = $1 AND runs = $2 AND status = $3 AND corrected = $4`,
		s.ID, was.Runs, was.Status, was.IsCorrected, s.Status, s.Runs, s.RetryBase, s.RawResponse,
		s.IsCorrected, s.Failure, used.Model, used.InputTokens, used.OutputTokens, used.CostUSD)
	if err != nil {
		return false, fmt.Errorf("saving generation: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// FinishGeneration writes the campaign, the generation and the next job, or nothing at all.
func (db *DB) FinishGeneration(
	ctx context.Context, c domain.Campaign, g domain.Generation, next *domain.Generation,
) (bool, error) {
	steps := []func(pgx.Tx) (bool, error){
		func(tx pgx.Tx) (bool, error) { return saveCampaign(ctx, tx, c) },
		func(tx pgx.Tx) (bool, error) {
			s := g.State()
			tag, err := tx.Exec(ctx, `UPDATE ai_calls SET status = $3, error = nullif($4, '')
				WHERE id = $1 AND runs = $2 AND status IN ('queued', 'running')`, s.ID, s.Runs, s.Status, s.Failure)
			if err != nil {
				return false, fmt.Errorf("finishing generation: %w", err)
			}
			return tag.RowsAffected() == 1, nil
		},
	}
	if next != nil {
		steps = append(steps, db.queueGeneration(ctx, *next))
	}
	return db.changed(ctx, steps...)
}

// OrphanGenerations finds locked campaigns without an unfinished job. Generation and job are written
// together, so one statement never sees only one of them.
func (db *DB) OrphanGenerations(ctx context.Context) ([]domain.GenerationID, error) {
	rows, err := db.pool.Query(ctx, `SELECT c.generation_id FROM campaigns c WHERE c.generation_id IS NOT NULL
		AND NOT EXISTS (SELECT 1 FROM river.river_job j WHERE j.kind = $1 AND j.finalized_at IS NULL
			AND j.args ->> 'generation_id' = c.generation_id::text)`, river.GenerateArgs{}.Kind())
	if err != nil {
		return nil, fmt.Errorf("finding orphan generations: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[domain.GenerationID])
	if err != nil {
		return nil, fmt.Errorf("finding orphan generations: %w", err)
	}
	return ids, nil
}
