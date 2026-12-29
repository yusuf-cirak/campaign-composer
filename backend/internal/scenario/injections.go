package scenario

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"go.uber.org/zap"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/obs"
)

func faultStep(f Fault) string { return "fault_" + f.ID }

// makeFault does one of the faults that the runner makes itself, at its time.
func (r *run) makeFault(ctx context.Context, f Fault) {
	if f.spec().ofAI {
		if err := r.finishKilling(ctx, f); err != nil && ctx.Err() == nil {
			r.log.Error("a fault could not be made", obs.Ctx(ctx), zap.String("fault", f.ID), zap.Error(err))
		}
		return
	}
	if pause(ctx, time.Until(f.starts(r.zeroAt()))) != nil {
		return
	}
	var err error
	switch {
	case f.spec().service != "":
		err = r.makeDeath(ctx, f)
	case f.Kind == approvedAgain:
		err = r.step(ctx, faultStep(f), r.approveAgain)
	default:
		err = r.step(ctx, faultStep(f), func(ctx context.Context) error { return r.closeConsents(ctx, f) })
	}
	if _, isDone := r.has(faultStep(f)); err != nil || !isDone {
		if err != nil && ctx.Err() == nil {
			r.log.Error("a fault could not be made", obs.Ctx(ctx), zap.String("fault", f.ID), zap.Error(err))
		}
		return
	}
	r.happened(ctx, Event{Source: sourceRunner, Kind: eventFaultStarted, Channel: f.Channel, Fault: f.ID})
}

// isMaking tells whether a fault has begun and is not over yet.
func (r *run) isMaking() bool {
	for _, f := range r.start.Faults {
		if isBegun, isDone := r.has(faultStep(f)); isBegun && !isDone {
			return true
		}
	}
	return false
}

// closeConsents closes the consent of a few people who still wait, as a STOP on another way would. The last
// ones in the line are taken, so that the check before the sending has a chance to see it.
func (r *run) closeConsents(ctx context.Context, f Fault) error {
	const people = 10
	list, err := r.database.closeConsents(ctx, r.start.Campaign, f, people)
	if err != nil || len(list) == 0 {
		return err
	}
	return r.write(entry{Closings: list})
}

func (d *database) closeConsents(ctx context.Context, id domain.CampaignID, f Fault, people int) ([]closing, error) {
	ctx, cancel := context.WithTimeout(ctx, databasePatience)
	defer cancel()
	rows, err := d.pool.Query(ctx, `WITH locked AS (
			SELECT k.customer_id, k.channel, d.id FROM customer_consents k JOIN deliveries d USING (customer_id, channel)
			WHERE d.campaign_id = $1 AND d.channel = $2 AND d.status = 'pending' AND k.allowed
			ORDER BY d.id DESC LIMIT $3 FOR NO KEY UPDATE OF k SKIP LOCKED)
		UPDATE customer_consents k SET allowed = false, updated_at = clock_timestamp()
		FROM locked l WHERE k.customer_id = l.customer_id AND k.channel = l.channel
		RETURNING l.id, k.updated_at`, id.String(), f.Channel, people)
	if err != nil {
		return nil, fmt.Errorf("closing consents: %w", err)
	}
	c := closing{Fault: f.ID}
	var list []closing
	if _, err := pgx.ForEachRow(rows, []any{&c.Delivery, &c.At}, func() error {
		list = append(list, c)
		return nil
	}); err != nil {
		return nil, fmt.Errorf("closing consents: %w", err)
	}
	return list, nil
}

// approveTwice launches with two equal requests at the same moment, as a double click or two tabs would.
func (r *run) approveTwice(ctx context.Context, version int64) error {
	answers, failures := make([]approval, 2), make([]error, 2)
	var both sync.WaitGroup
	for i := range answers {
		both.Go(func() { answers[i], failures[i] = r.answerOf(ctx, version) })
	}
	both.Wait()
	isLaunched := slices.ContainsFunc(answers, func(a approval) bool { return a.Code == "" || a.Code == domain.ErrAlreadyLaunched.Code })
	if err := errors.Join(failures...); err != nil {
		return err
	}
	if !isLaunched {
		return errors.New("nobody could launch the campaign")
	}
	return r.write(entry{Approvals: answers})
}

// approveAgain repeats the same request while the campaign is being sent.
func (r *run) approveAgain(ctx context.Context) error {
	r.mu.Lock()
	version := r.approvals[0].Version // the launch wrote it before any fault begins
	r.mu.Unlock()
	answer, err := r.answerOf(ctx, version)
	if err != nil {
		return err
	}
	return r.write(entry{Approvals: []approval{answer}})
}

func (r *run) answerOf(ctx context.Context, version int64) (approval, error) {
	err := r.approve(ctx, version)
	answer := approval{At: time.Now(), Version: version}
	var refused *refusal
	if errors.As(err, &refused) && refused.status == http.StatusConflict {
		answer.Code, err = refused.code, nil
	}
	return answer, err
}

// checkReading is what one look found: messages sent until Through, whose question was brought forward.
type checkReading struct {
	Through  time.Time    `json:"through"`
	Channels []firstCheck `json:"channels"`
}

// bringChecksForward lets the application ask the provider after 20 seconds instead of 5 or 15 minutes. The
// time that it had planned is kept first, as proof. Only the run's own campaign is touched, and the
// application's code knows nothing of it.
func (r *run) bringChecksForward(ctx context.Context) {
	r.mu.Lock()
	since, isJudged := r.checksAt, r.audit != nil
	r.mu.Unlock()
	if since.IsZero() || isJudged {
		return // not launched yet, or over
	}
	through, err := r.database.bringChecksForward(ctx, r.start.Campaign, since, func(found *checkReading) error {
		return r.write(entry{Checks: found})
	})
	if err != nil {
		r.log.Debug("questions not brought forward", obs.Ctx(ctx), zap.Error(err))
		return
	}
	r.mu.Lock()
	r.checksAt = through
	r.mu.Unlock()
}

// bringChecksForward changes only messages sent since the last look: a later question has a time of its own,
// which is not the first one. Rows that the application holds are left for the next look, so the run can
// never be part of a deadlock.
func (d *database) bringChecksForward(
	ctx context.Context, id domain.CampaignID, since time.Time, keep func(*checkReading) error,
) (through time.Time, err error) {
	ctx, cancel := context.WithTimeout(ctx, databasePatience)
	defer cancel()
	// overlap covers messages whose time is older than their commit. It is shorter than the new wait, so
	// nobody who was asked about is seen again.
	const overlap = 10 * time.Second
	err = pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&through); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `WITH locked AS (
				SELECT id, next_check_at AS planned FROM deliveries WHERE campaign_id = $1 AND status = 'provider_sent'
					AND provider_sent_at > $2 AND next_check_at > provider_sent_at + interval '20 seconds'
				FOR NO KEY UPDATE SKIP LOCKED),
			changed AS (UPDATE deliveries d SET next_check_at = d.provider_sent_at + interval '20 seconds'
				FROM locked l WHERE d.id = l.id RETURNING d.channel, l.planned - d.provider_sent_at AS wait)
			SELECT channel, count(*), (extract(epoch FROM min(wait)) * 1000)::bigint, (extract(epoch FROM max(wait)) * 1000)::bigint
			FROM changed GROUP BY channel`, id.String(), since.Add(-overlap))
		if err != nil {
			return err
		}
		found, err := pgx.CollectRows(rows, pgx.RowToStructByPos[firstCheck])
		if err != nil || len(found) == 0 {
			return err
		}
		return keep(&checkReading{Through: through, Channels: found})
	})
	if err != nil {
		return time.Time{}, fmt.Errorf("bringing the questions forward: %w", err)
	}
	return through, nil
}
