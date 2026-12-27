// Package worker runs background jobs by calling use cases.
package worker

import (
	"context"
	"errors"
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
}

// New registers every job.
func New(o Options) *river.Workers {
	workers := river.NewWorkers()
	river.AddWorker(workers, river.WorkFunc(func(ctx context.Context, _ *river.Job[jobs.CleanupArgs]) error {
		return o.Cleanup.Run(ctx)
	}))
	river.AddWorker(workers, river.WorkFunc(func(ctx context.Context, _ *river.Job[jobs.WatchArgs]) error {
		return errors.Join(o.Generator.ReleaseOrphans(ctx), o.Preparer.FailAbandoned(ctx))
	}))
	river.AddWorker(workers, &generate{generator: o.Generator})
	river.AddWorker(workers, &prepare{preparer: o.Preparer})
	return workers
}

type prepare struct {
	river.WorkerDefaults[jobs.PrepareArgs]
	preparer *delivery.Preparer
}

func (*prepare) Timeout(*river.Job[jobs.PrepareArgs]) time.Duration { return jobs.PrepareTimeout }

func (w *prepare) Work(ctx context.Context, job *river.Job[jobs.PrepareArgs]) error {
	return w.preparer.Run(ctx, job.Args.CampaignID)
}

type generate struct {
	river.WorkerDefaults[jobs.GenerateArgs]
	generator *composer.Generator
}

func (*generate) Timeout(*river.Job[jobs.GenerateArgs]) time.Duration { return jobs.GenerateTimeout }

func (w *generate) Work(ctx context.Context, job *river.Job[jobs.GenerateArgs]) error {
	return w.generator.Run(ctx, job.Args.GenerationID)
}

// Periodic lists the jobs that start on a clock. River's leader inserts them once for all workers.
func Periodic() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		every(time.Hour, jobs.CleanupArgs{}),
		every(time.Minute, jobs.WatchArgs{}),
	}
}

func every(interval time.Duration, args river.JobArgs) *river.PeriodicJob {
	return river.NewPeriodicJob(river.PeriodicInterval(interval),
		func() (river.JobArgs, *river.InsertOpts) { return args, nil },
		&river.PeriodicJobOpts{RunOnStart: true})
}
