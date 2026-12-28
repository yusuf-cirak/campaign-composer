// Command worker runs the background jobs.
package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"go.uber.org/zap"

	"smart-campaign-composer/internal/application/composer"
	"smart-campaign-composer/internal/application/delivery"
	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/infrastructure/bootstrap"
	"smart-campaign-composer/internal/infrastructure/config"
	"smart-campaign-composer/internal/infrastructure/llm"
	"smart-campaign-composer/internal/infrastructure/provider"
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
	// A wrong provider or model must stop the start, so it is checked before everything else.
	if err := llm.CheckModel(cfg.AIProvider, cfg.AIModel); err != nil {
		return err
	}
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

	ai, closeAI, err := newAI(ctx, cfg, shared.Log)
	if err != nil {
		return err
	}
	defer closeAI()
	var off []string
	if !cfg.ConsentToggler {
		off = append(off, river.ToggleArgs{}.Kind())
	}
	messages := provider.NewClient(cfg.ProviderURL, cfg.ProviderKey.Reveal())
	results := delivery.NewResults(shared.DB, messages, provider.Codes{}, cfg.RetryWaits, shared.Log)
	sender := delivery.NewSender(shared.DB, messages, valkey.NewReceipts(shared.Valkey), results, cfg.ButtonURL, shared.Log)
	defer sender.Wait()
	client, err := river.NewClient(shared.Pool, shared.Log, river.ClientOptions{
		Workers: worker.New(worker.Options{
			Cleanup:   delivery.NewCleanup(shared.DB),
			Generator: composer.NewGenerator(shared.DB, valkey.NewDrafts(shared.Valkey), ai, cfg.AIDailyBudget, shared.Log),
			Preparer:  delivery.NewPreparer(shared.DB, shared.Log),
			Sender:    sender,
			Results:   results,
			Canceller: delivery.NewCanceller(shared.DB, shared.Log),
			Toggler:   delivery.NewToggler(shared.DB),
		}),
		Periodic: worker.Periodic(off...),
	})
	if err != nil {
		return err
	}
	shared.Log.Info("worker is ready")
	return bootstrap.Run(ctx, func(ctx context.Context) error { return river.Run(ctx, client, drain) })
}

// newAI picks the real AI when there is a key, and the ready-made answers otherwise.
func newAI(ctx context.Context, cfg config.Worker, log *zap.Logger) (composer.LLM, func(), error) {
	if !cfg.AIKey.IsSet() {
		return llm.Mock{Pace: mockPace}, func() {}, nil
	}
	live, err := llm.NewLive(ctx, llm.LiveOptions{
		Key: cfg.AIKey.Reveal(), Provider: cfg.AIProvider, Model: cfg.AIModel, Log: log,
		Policy: domain.ContentPolicy{AllowedDomains: cfg.AllowedDomains},
	})
	if err != nil {
		return nil, nil, err
	}
	return live, live.Close, nil
}
