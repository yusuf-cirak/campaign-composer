package river_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	riverlib "github.com/riverqueue/river"
	"go.uber.org/zap"

	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/infrastructure/river"
	"smart-campaign-composer/internal/test/testkit"
)

func TestJobs_FollowTheTransaction(t *testing.T) {
	t.Parallel()
	db := testkit.NewDB(t, testkit.Empty)
	jobs, err := river.NewJobs(db.Pool)
	if err != nil {
		t.Fatal(err)
	}
	kept, dropped := domain.NewGenerationID(), domain.NewGenerationID()
	done := make(chan domain.GenerationID, 2)
	workers := riverlib.NewWorkers()
	riverlib.AddWorker(workers, riverlib.WorkFunc(func(_ context.Context, job *riverlib.Job[river.GenerateArgs]) error {
		done <- job.Args.GenerationID
		return nil
	}))
	client, err := river.NewClient(db.Pool, zap.NewNop(), river.ClientOptions{Workers: workers, PollInterval: 100 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	stopped := make(chan error, 1)
	go func() { stopped <- river.Run(ctx, client, 10*time.Second) }()

	rollback := errors.New("rollback")
	insert := func(id domain.GenerationID, result error) {
		err := pgx.BeginFunc(ctx, db.Pool, func(tx pgx.Tx) error {
			return errors.Join(jobs.Insert(ctx, tx, river.GenerateArgs{GenerationID: id}), result)
		})
		if !errors.Is(err, result) {
			t.Error(err)
		}
	}
	insert(dropped, rollback)
	insert(kept, nil)
	if got := <-done; got != kept {
		t.Errorf("ran %v, want only the committed job", got)
	}
	cancel()
	if err := <-stopped; err != nil {
		t.Error(err)
	}
	if n := testkit.Query[int](t, db, "SELECT count(*) FROM river.river_job WHERE kind = 'ai.generate'"); n != 1 {
		t.Errorf("%d jobs, want 1", n)
	}
}

func TestRun_FinishesTheRunningJobBeforeStopping(t *testing.T) {
	t.Parallel()
	db := testkit.NewDB(t, testkit.Empty)
	jobs, err := river.NewJobs(db.Pool)
	if err != nil {
		t.Fatal(err)
	}
	started, release := make(chan struct{}), make(chan struct{})
	workers := riverlib.NewWorkers()
	riverlib.AddWorker(workers, riverlib.WorkFunc(func(ctx context.Context, _ *riverlib.Job[river.SendArgs]) error {
		close(started)
		<-release
		return ctx.Err()
	}))
	client, err := river.NewClient(db.Pool, zap.NewNop(), river.ClientOptions{Workers: workers, PollInterval: 100 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	if err := pgx.BeginFunc(t.Context(), db.Pool, func(tx pgx.Tx) error {
		return jobs.Insert(t.Context(), tx, river.SendArgs{Channel: domain.SMS})
	}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	stopped := make(chan error, 1)
	go func() { stopped <- river.Run(ctx, client, 10*time.Second) }()
	<-started
	cancel()
	select {
	case err := <-stopped:
		t.Fatal("stopped while a job was running", err)
	case <-time.After(200 * time.Millisecond): // proves a negative: nothing to poll for
	}
	close(release)
	if err := <-stopped; err != nil {
		t.Error(err)
	}
	if state := testkit.Query[string](t, db, "SELECT state::text FROM river.river_job"); state != "completed" {
		t.Errorf("the job is %s, want completed", state)
	}
}

func TestJobs_WakePullsOnlyScheduledJobs(t *testing.T) {
	t.Parallel()
	db := testkit.NewDB(t, testkit.Empty)
	jobs, err := river.NewJobs(db.Pool)
	if err != nil {
		t.Fatal(err)
	}
	in := func(run func(tx pgx.Tx) error) {
		t.Helper()
		if err := pgx.BeginFunc(t.Context(), db.Pool, run); err != nil {
			t.Fatal(err)
		}
	}
	args := river.SendArgs{Channel: domain.SMS}
	in(func(tx pgx.Tx) error { return jobs.InsertAt(t.Context(), tx, args, time.Now().Add(time.Hour)) })
	in(func(tx pgx.Tx) error {
		if err := jobs.Follow(t.Context(), tx, args, time.Now()); err == nil {
			t.Error("a skipped chain job was not reported")
		}
		return nil
	})
	in(func(tx pgx.Tx) error {
		isChanged, err := jobs.Wake(t.Context(), tx, args)
		if !isChanged {
			t.Error("a scheduled job was not pulled forward")
		}
		return err
	})
	if state := testkit.Query[string](t, db, "SELECT state::text FROM river.river_job"); state != "available" {
		t.Errorf("state %s after wake, want available", state)
	}
	testkit.Exec(t, db, "UPDATE river.river_job SET state = 'retryable', scheduled_at = now() + interval '1 minute'")
	in(func(tx pgx.Tx) error {
		isChanged, err := jobs.Wake(t.Context(), tx, args)
		if isChanged {
			t.Error("a job waiting after an error was pulled forward")
		}
		return err
	})
}
