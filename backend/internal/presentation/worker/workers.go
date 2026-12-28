// Package worker runs background jobs by calling use cases.
package worker

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/riverqueue/river"

	"smart-campaign-composer/internal/application/composer"
	"smart-campaign-composer/internal/application/delivery"
	jobs "smart-campaign-composer/internal/infrastructure/river"
)

// Options are the use cases the jobs call.
type Options struct {
	Cleanup   *delivery.Cleanup
	Generator *composer.Generator
	Preparer  *delivery.Preparer
	Sender    *delivery.Sender
	Results   *delivery.Results
	Canceller *delivery.Canceller
	Toggler   *delivery.Toggler
}

// New registers every job.
func New(o Options) *river.Workers {
	workers := river.NewWorkers()
	river.AddWorker(workers, river.WorkFunc(func(ctx context.Context, _ *river.Job[jobs.CleanupArgs]) error {
		return o.Cleanup.DeleteOldRecords(ctx)
	}))
	river.AddWorker(workers, river.WorkFunc(func(ctx context.Context, _ *river.Job[jobs.WatchArgs]) error {
		return errors.Join(o.Generator.ReleaseOrphans(ctx), o.Preparer.FailAbandoned(ctx))
	}))
	river.AddWorker(workers, river.WorkFunc(func(ctx context.Context, _ *river.Job[jobs.WakeArgs]) error {
		return errors.Join(o.Sender.WakeChannels(ctx), o.Results.Wake(ctx))
	}))
	river.AddWorker(workers, river.WorkFunc(func(ctx context.Context, _ *river.Job[jobs.ProcessWebhooksArgs]) error {
		return o.Results.ProcessWebhookEvents(ctx)
	}))
	river.AddWorker(workers, river.WorkFunc(func(ctx context.Context, _ *river.Job[jobs.CheckArgs]) error {
		return o.Results.Reconcile(ctx)
	}))
	river.AddWorker(workers, river.WorkFunc(func(ctx context.Context, job *river.Job[jobs.CancelArgs]) error {
		return o.Canceller.SkipWaiting(ctx, job.Args.CampaignID, job.Args.Channel)
	}))
	river.AddWorker(workers, river.WorkFunc(func(ctx context.Context, _ *river.Job[jobs.ToggleArgs]) error {
		return o.Toggler.Toggle(ctx)
	}))
	river.AddWorker(workers, river.WorkFunc(func(ctx context.Context, job *river.Job[jobs.RevertConsentsArgs]) error {
		return o.Toggler.Revert(ctx, job.Args.Changes)
	}))
	river.AddWorker(workers, &send{sender: o.Sender})
	river.AddWorker(workers, &generate{generator: o.Generator})
	river.AddWorker(workers, &prepare{preparer: o.Preparer})
	return workers
}

type send struct {
	river.WorkerDefaults[jobs.SendArgs]
	sender *delivery.Sender
}

func (*send) Timeout(*river.Job[jobs.SendArgs]) time.Duration { return jobs.SendTimeout }

func (w *send) Work(ctx context.Context, job *river.Job[jobs.SendArgs]) error {
	defer jobs.AwaitReplacement(ctx, job.JobRow)
	return w.sender.SendTurn(ctx, delivery.Job{ID: job.ID, Attempt: job.Attempt}, job.Args.Channel)
}

type prepare struct {
	river.WorkerDefaults[jobs.PrepareArgs]
	preparer *delivery.Preparer
}

func (*prepare) Timeout(*river.Job[jobs.PrepareArgs]) time.Duration { return jobs.PrepareTimeout }

func (w *prepare) Work(ctx context.Context, job *river.Job[jobs.PrepareArgs]) error {
	return w.preparer.PrepareRecipients(ctx, job.Args.CampaignID)
}

type generate struct {
	river.WorkerDefaults[jobs.GenerateArgs]
	generator *composer.Generator
}

func (*generate) Timeout(*river.Job[jobs.GenerateArgs]) time.Duration { return jobs.GenerateTimeout }

func (w *generate) Work(ctx context.Context, job *river.Job[jobs.GenerateArgs]) error {
	again, err := w.generator.Generate(ctx, job.Args.GenerationID)
	if err != nil || again == 0 {
		return err
	}
	return river.JobSnooze(again)
}

// Periodic lists the jobs that start on a clock. River's leader inserts them once for all workers.
// The kinds in without stay off.
func Periodic(without ...string) []*river.PeriodicJob {
	const wakeEvery, toggleEvery = 5 * time.Second, 5 * time.Second
	var list []*river.PeriodicJob
	add := func(interval time.Duration, args river.JobArgs) {
		if !slices.Contains(without, args.Kind()) {
			list = append(list, every(interval, args))
		}
	}
	add(time.Hour, jobs.CleanupArgs{})
	add(time.Minute, jobs.WatchArgs{})
	add(time.Minute, jobs.CheckArgs{})
	add(wakeEvery, jobs.WakeArgs{})
	add(toggleEvery, jobs.ToggleArgs{})
	return list
}

func every(interval time.Duration, args river.JobArgs) *river.PeriodicJob {
	return river.NewPeriodicJob(river.PeriodicInterval(interval),
		func() (river.JobArgs, *river.InsertOpts) { return args, nil },
		&river.PeriodicJobOpts{RunOnStart: true})
}
