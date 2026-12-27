// Command worker runs the background jobs.
package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"smart-campaign-composer/internal/application/composer"
	"smart-campaign-composer/internal/application/delivery"
	"smart-campaign-composer/internal/infrastructure/bootstrap"
	"smart-campaign-composer/internal/infrastructure/config"
	"smart-campaign-composer/internal/infrastructure/llm"
	"smart-campaign-composer/internal/infrastructure/river"
	"smart-campaign-composer/internal/infrastructure/valkey"
	"smart-campaign-composer/internal/presentation/worker"
)

// drain is longer than the longest job, an AI generation of two minutes.
const drain = 130 * time.Second

// mockPace makes the texts of test mode appear at about the speed of a real AI.
const mockPace = 80 * time.Millisecond

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.LoadWorker(os.Environ())
	if err != nil {
		return err
	}
	ctx, stop := bootstrap.SignalContext()
	defer stop()
	shared, err := bootstrap.Open(ctx, "worker", cfg.Base, os.Stdout)
	if err != nil {
		return err
	}
	defer shared.Close()
	stopInternal, err := bootstrap.StartInternal(ctx, cfg.InternalAddr, shared.Telemetry.Metrics, shared.Pool.Ping)
	if err != nil {
		return err
	}
	defer stopInternal()

	client, err := river.NewClient(shared.Pool, shared.Log, river.ClientOptions{
		Workers: worker.New(worker.Options{
			Cleanup:   delivery.NewCleanup(shared.DB),
			Generator: composer.NewGenerator(shared.DB, valkey.NewDrafts(shared.Valkey), llm.Mock{Pace: mockPace}, shared.Log),
		}),
		Periodic: worker.Periodic(),
	})
	if err != nil {
		return err
	}
	shared.Log.Info("worker is ready")
	return bootstrap.Run(ctx, func(ctx context.Context) error { return river.Run(ctx, client, drain) })
}
