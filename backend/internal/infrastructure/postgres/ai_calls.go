package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"smart-campaign-composer/internal/application/composer"
	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/infrastructure/river"
)

const generationColumns = `id, campaign_id, kind, coalesce(instruction, ''), status, runs, retry_base, raw_response,
	corrected, coalesce(error, ''), run_started_at`

func scanGeneration(row pgx.Row, more ...any) (domain.Generation, error) {
	var s domain.GenerationState
	err := row.Scan(append([]any{
		&s.ID, &s.CampaignID, &s.Kind, &s.Instruction, &s.Status, &s.Runs, &s.RetryBase, &s.RawResponse,
		&s.IsCorrected, &s.Failure, &s.RunStarted,
	}, more...)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Generation{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.Generation{}, fmt.Errorf("reading generation: %w", err)
	}
	return domain.RestoreGeneration(s)
}

func (db *DB) Generation(ctx context.Context, id domain.GenerationID) (g domain.Generation, now time.Time, err error) {
	g, err = scanGeneration(db.pool.QueryRow(ctx,
		"SELECT "+generationColumns+", statement_timestamp() FROM ai_calls WHERE id = $1", id), &now)
	return g, now, err
}

// LatestGeneration is the one the screen shows: the running one, or else the last one.
func (db *DB) LatestGeneration(ctx context.Context, id domain.CampaignID) (domain.Generation, error) {
	return latestGeneration(ctx, db.pool, id)
}

func latestGeneration(ctx context.Context, q rowQuerier, id domain.CampaignID) (domain.Generation, error) {
	return scanGeneration(q.QueryRow(ctx, "SELECT "+generationColumns+` FROM ai_calls WHERE campaign_id = $1
		ORDER BY created_at DESC, id DESC LIMIT 1`, id))
}

// StartGeneration locks the campaign with a new generation and queues it.
func (db *DB) StartGeneration(ctx context.Context, c domain.Campaign, g domain.Generation) (bool, error) {
	return db.changed(ctx,
		func(tx *transaction) (bool, error) { return saveCampaign(ctx, tx, c) },
		db.queueGeneration(ctx, g))
}

func (db *DB) queueGeneration(ctx context.Context, g domain.Generation) func(*transaction) (bool, error) {
	return func(tx *transaction) (bool, error) {
		s := g.State()
		// The newest generation is the one shown, so it must be later than the others even when it follows
		// in the same transaction or after the clock jumped back. The campaign row is locked here.
		tag, err := tx.Exec(ctx, `INSERT INTO ai_calls (id, campaign_id, kind, instruction, status, created_at)
			SELECT $1, $2, $3, nullif($4, ''), $5,
				greatest(clock_timestamp(), max(created_at) + interval '1 microsecond')
			FROM ai_calls WHERE campaign_id = $2 ON CONFLICT (id) DO NOTHING`,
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
		func(tx *transaction) (bool, error) { return saveCampaign(ctx, tx, c) },
		func(tx *transaction) (bool, error) { return saveGeneration(ctx, tx, before, after, composer.Usage{}) },
		func(tx *transaction) (bool, error) {
			return true, db.jobs.Insert(ctx, tx, river.GenerateArgs{GenerationID: after.ID()})
		})
}

// SaveProgress stores a running generation.
func (db *DB) SaveProgress(
	ctx context.Context, before, after domain.Generation, spent composer.Spent,
) (bool, error) {
	return db.changed(ctx,
		func(tx *transaction) (bool, error) { return saveGeneration(ctx, tx, before, after, spent.Usage) },
		func(tx *transaction) (bool, error) {
			return true, settleBudget(ctx, tx, spent.Budget)
		})
}

// saveGeneration requires the run number and the state that were read. A run that froze and woke up
// late therefore changes nothing.
func saveGeneration(ctx context.Context, tx *transaction, before, after domain.Generation, used composer.Usage) (bool, error) {
	was, s := before.State(), after.State()
	tag, err := tx.Exec(ctx, `UPDATE ai_calls SET status = $5, runs = $6, retry_base = $7, raw_response = $8,
		corrected = $9, error = nullif($10, ''), model = coalesce(nullif($11, ''), model),
		input_tokens = input_tokens + $12, output_tokens = output_tokens + $13, cost_usd = cost_usd + $14::float8::numeric,
		run_started_at = $15
		WHERE id = $1 AND runs = $2 AND status = $3 AND corrected = $4`,
		s.ID, was.Runs, was.Status, was.IsCorrected, s.Status, s.Runs, s.RetryBase, s.RawResponse,
		s.IsCorrected, s.Failure, used.Model, used.InputTokens, used.OutputTokens, used.CostUSD, s.RunStarted)
	if err != nil {
		return false, fmt.Errorf("saving generation: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// FinishGeneration writes the campaign, the generation and the next job, or nothing at all.
func (db *DB) FinishGeneration(
	ctx context.Context, c domain.Campaign, g domain.Generation, next *domain.Generation,
) (bool, error) {
	steps := []func(*transaction) (bool, error){
		func(tx *transaction) (bool, error) { return saveCampaign(ctx, tx, c) },
		func(tx *transaction) (bool, error) {
			sql, args := generationEnd(g)
			tag, err := tx.Exec(ctx, sql, args...)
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

func generationEnd(g domain.Generation) (sql string, args []any) {
	s := g.State()
	return `UPDATE ai_calls SET status = $3, error = nullif($4, '')
		WHERE id = $1 AND runs = $2 AND status IN ('queued', 'running')`, []any{s.ID, s.Runs, s.Status, s.Failure}
}

// EndGenerations writes the campaigns and their generations in one round trip, or nothing at all.
func (db *DB) EndGenerations(ctx context.Context, held []composer.Held) (bool, error) {
	return db.changed(ctx, func(tx *transaction) (bool, error) {
		isDone := true
		note := func(tag pgconn.CommandTag) error {
			isDone = isDone && tag.RowsAffected() == 1
			return nil
		}
		var batch pgx.Batch
		for _, h := range held {
			sql, args := campaignUpdate(h.Campaign)
			batch.Queue(sql, args...).Exec(note)
			sql, args = generationEnd(h.Generation)
			batch.Queue(sql, args...).Exec(note)
		}
		if err := tx.SendBatch(ctx, &batch).Close(); err != nil {
			return false, fmt.Errorf("ending generations: %w", err)
		}
		return isDone, nil
	})
}

// OrphanGenerations finds locked campaigns without an unfinished job. Generation and job are written
// together, so one statement never sees only one of them.
func (db *DB) OrphanGenerations(ctx context.Context) ([]composer.Held, error) {
	campaigns, err := collectCampaigns(db.pool.Query(ctx, "SELECT "+campaignColumns+` FROM campaigns c
		WHERE c.generation_id IS NOT NULL
			AND NOT EXISTS (SELECT 1 FROM river.river_job j WHERE j.kind = $1 AND j.finalized_at IS NULL
				AND j.args ->> 'generation_id' = c.generation_id::text) ORDER BY id`, river.GenerateArgs{}.Kind()))
	if err != nil || len(campaigns) == 0 {
		return nil, err
	}
	rows, err := db.pool.Query(ctx, "SELECT "+generationColumns+", statement_timestamp() FROM ai_calls WHERE id = ANY($1)",
		column(campaigns, func(c domain.Campaign) *domain.GenerationID { return c.State().GenerationID }))
	if err != nil {
		return nil, fmt.Errorf("reading orphan generations: %w", err)
	}
	var readAt time.Time
	generations, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Generation, error) {
		return scanGeneration(row, &readAt)
	})
	if err != nil {
		return nil, fmt.Errorf("reading orphan generations: %w", err)
	}
	held := make([]composer.Held, 0, len(campaigns))
	for _, c := range campaigns {
		for _, g := range generations {
			if c.IsLockedBy(g.ID()) {
				held = append(held, composer.Held{Campaign: c, Generation: g, ReadAt: readAt})
			}
		}
	}
	return held, nil
}
