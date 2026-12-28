// Package river defines the background jobs and how they are inserted.
package river

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivertype"

	"smart-campaign-composer/internal/domain"
)

// Schema holds River's own tables.
const Schema = "river"

// Every channel has its own queue, and slow AI calls do not hold up the rest.
const (
	QueueDefault = river.QueueDefault
	QueueAI      = "ai"
)

func SendQueue(channel domain.Channel) string { return "send_" + string(channel) }

// Fixed on purpose: a rescue time below a job timeout would treat running jobs as crashed.
const (
	SendTimeout        = 30 * time.Second
	SendRescueAfter    = time.Minute
	GenerateTimeout    = domain.LongestRun - 30*time.Second // a run is over before anybody treats it as lost
	PrepareTimeout     = 5 * time.Minute
	PrepareMaxAttempts = 5
	defaultTimeout     = time.Minute
	manyAttempts       = 1000 // chain jobs never give up on their own
)

// unfinished is River's default without completed: a new job may follow a finished one.
var unfinished = []rivertype.JobState{
	rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRetryable,
	rivertype.JobStateRunning, rivertype.JobStateScheduled,
}

func one(queue string, maxAttempts int) river.InsertOpts {
	return river.InsertOpts{
		Queue: queue, MaxAttempts: maxAttempts,
		UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: unfinished},
	}
}

// GenerateArgs runs one AI generation.
type GenerateArgs struct {
	GenerationID domain.GenerationID `json:"generation_id"`
}

func (GenerateArgs) Kind() string { return "ai.generate" }

// InsertOpts asks for no uniqueness: a retry may arrive while the failed job is still closing, and a
// skipped insert would lose it. The row's state lets only one job work.
func (GenerateArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: QueueAI, MaxAttempts: 5}
}

// PrepareArgs writes the recipients of a launched campaign.
type PrepareArgs struct {
	CampaignID domain.CampaignID `json:"campaign_id"`
}

func (PrepareArgs) Kind() string                 { return "recipients.prepare" }
func (PrepareArgs) InsertOpts() river.InsertOpts { return one(QueueDefault, PrepareMaxAttempts) }

// SendArgs sends one batch of a channel. At most one unfinished job exists per channel.
type SendArgs struct {
	Channel domain.Channel `json:"channel"`
}

func (SendArgs) Kind() string                   { return "delivery.send" }
func (a SendArgs) InsertOpts() river.InsertOpts { return one(SendQueue(a.Channel), manyAttempts) }

// ProcessWebhooksArgs turns stored webhook events into results.
type ProcessWebhooksArgs struct{}

func (ProcessWebhooksArgs) Kind() string                 { return "webhook.process" }
func (ProcessWebhooksArgs) InsertOpts() river.InsertOpts { return one(QueueDefault, manyAttempts) }

// CancelArgs skips everyone still waiting in a cancelled channel.
type CancelArgs struct {
	CampaignID domain.CampaignID `json:"campaign_id"`
	Channel    domain.Channel    `json:"channel"`
}

func (CancelArgs) Kind() string                 { return "channel.cancel" }
func (CancelArgs) InsertOpts() river.InsertOpts { return one(QueueDefault, manyAttempts) }

// RevertConsentsArgs undoes one round of the consent toggler.
type RevertConsentsArgs struct {
	Changes []domain.ConsentChange `json:"changes"`
}

func (RevertConsentsArgs) Kind() string { return "consent.revert" }
func (RevertConsentsArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: manyAttempts}
}

// Periodic jobs. Their kinds start with telemetry.PeriodicPrefix, so an idle run leaves no trace.
type (
	WakeArgs     struct{}
	CheckArgs    struct{}
	WatchArgs    struct{}
	ToggleArgs   struct{}
	CleanupArgs  struct{}
	periodicOpts struct{}
)

func (periodicOpts) InsertOpts() river.InsertOpts { return one(QueueDefault, 1) }

func (WakeArgs) Kind() string    { return "periodic.wake" }
func (CheckArgs) Kind() string   { return "periodic.check" }
func (WatchArgs) Kind() string   { return "periodic.watch" }
func (ToggleArgs) Kind() string  { return "periodic.consent_toggle" }
func (CleanupArgs) Kind() string { return "periodic.cleanup" }

func (WakeArgs) InsertOpts() river.InsertOpts    { return periodicOpts{}.InsertOpts() }
func (CheckArgs) InsertOpts() river.InsertOpts   { return periodicOpts{}.InsertOpts() }
func (WatchArgs) InsertOpts() river.InsertOpts   { return periodicOpts{}.InsertOpts() }
func (ToggleArgs) InsertOpts() river.InsertOpts  { return periodicOpts{}.InsertOpts() }
func (CleanupArgs) InsertOpts() river.InsertOpts { return periodicOpts{}.InsertOpts() }

// Jobs inserts jobs inside the caller's transaction. It never runs any.
type Jobs struct{ client *river.Client[pgx.Tx] }

func NewJobs(pool *pgxpool.Pool) (*Jobs, error) {
	client, err := river.NewClient(riverpgxv5.New(pool), &river.Config{Schema: Schema, Middleware: tracing()})
	if err != nil {
		return nil, fmt.Errorf("creating insert-only river client: %w", err)
	}
	return &Jobs{client: client}, nil
}

// Insert adds a job. An unfinished twin already does the work, so being skipped is fine.
func (j *Jobs) Insert(ctx context.Context, tx pgx.Tx, args river.JobArgs) error {
	_, err := j.insert(ctx, tx, args, time.Time{})
	return err
}

// InsertMany adds a job for each of the channels in one statement. Like Insert, it passes over twins.
func (j *Jobs) InsertMany(ctx context.Context, tx pgx.Tx, args []CancelArgs) error {
	params := make([]river.InsertManyParams, len(args))
	for i, a := range args {
		params[i].Args = a
	}
	if _, err := j.client.InsertManyTx(ctx, tx, params); err != nil {
		return fmt.Errorf("inserting %d jobs %s: %w", len(args), CancelArgs{}.Kind(), err)
	}
	return nil
}

// InsertAt adds a job that starts later.
func (j *Jobs) InsertAt(ctx context.Context, tx pgx.Tx, args river.JobArgs, at time.Time) error {
	_, err := j.insert(ctx, tx, args, at)
	return err
}

// Follow adds the next job of a chain. The current one was completed in this transaction, so a
// skipped insert means the chain would break: the caller must roll back.
func (j *Jobs) Follow(ctx context.Context, tx pgx.Tx, args river.JobArgs, at time.Time) error {
	result, err := j.insert(ctx, tx, args, at)
	if err != nil {
		return err
	}
	if result.UniqueSkippedAsDuplicate {
		return errors.New("next job of the chain was skipped as a duplicate")
	}
	return nil
}

// Wake makes sure a job runs now: it inserts one, or pulls a scheduled one forward. A retryable job
// is left alone, because it waits after an error. It reports whether anything changed.
func (j *Jobs) Wake(ctx context.Context, tx pgx.Tx, args river.JobArgs) (bool, error) {
	result, err := j.insert(ctx, tx, args, time.Time{})
	if err != nil || !result.UniqueSkippedAsDuplicate {
		return err == nil, err
	}
	if result.Job.State != rivertype.JobStateScheduled {
		return false, nil
	}
	if _, err := j.client.JobRetryTx(ctx, tx, result.Job.ID); err != nil {
		return false, fmt.Errorf("pulling job %s forward: %w", args.Kind(), err)
	}
	return true, nil
}

func (j *Jobs) insert(
	ctx context.Context, tx pgx.Tx, args river.JobArgs, at time.Time,
) (*rivertype.JobInsertResult, error) {
	var opts *river.InsertOpts
	if !at.IsZero() {
		opts = &river.InsertOpts{ScheduledAt: at}
	}
	result, err := j.client.InsertTx(ctx, tx, args, opts)
	if err != nil {
		return nil, fmt.Errorf("inserting job %s: %w", args.Kind(), err)
	}
	return result, nil
}

// Current is the running job, passed to the transaction that completes it.
type Current struct {
	ID      int64
	Attempt int
}

// Complete finishes the job inside tx. It reports false when this run froze and another worker has
// taken the job over: then the chain belongs to that worker.
func (c Current) Complete(ctx context.Context, tx pgx.Tx) (isOurs bool, err error) {
	var attempt int
	err = tx.QueryRow(ctx,
		"SELECT attempt FROM river.river_job WHERE id = $1 AND state = 'running' FOR UPDATE", c.ID).Scan(&attempt)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("checking job attempt: %w", err)
	}
	if attempt != c.Attempt {
		return false, nil
	}
	job := &river.Job[SendArgs]{JobRow: &rivertype.JobRow{ID: c.ID, State: rivertype.JobStateRunning}}
	if _, err := river.JobCompleteTx[*riverpgxv5.Driver](ctx, tx, job); err != nil {
		return false, fmt.Errorf("completing job: %w", err)
	}
	return true, nil
}

// AwaitReplacement keeps a run that froze and lost its job from returning while its replacement works.
// River would book the return on the shared job row and end the replacement's job.
func AwaitReplacement(ctx context.Context, job *rivertype.JobRow) {
	const longest = 2 * SendRescueAfter
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), longest)
	defer cancel()
	client := river.ClientFromContext[pgx.Tx](ctx)
	for {
		now, err := client.JobGet(ctx, job.ID)
		if err != nil || now.State != rivertype.JobStateRunning || now.Attempt == job.Attempt {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}
