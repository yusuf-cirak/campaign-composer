// Command api serves the HTTP API, the live stream and the provider's webhook.
package main

import (
	"fmt"
	"os"

	"smart-campaign-composer/internal/application/campaign"
	"smart-campaign-composer/internal/application/composer"
	"smart-campaign-composer/internal/application/delivery"
	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/infrastructure/bootstrap"
	"smart-campaign-composer/internal/infrastructure/config"
	"smart-campaign-composer/internal/infrastructure/valkey"
	"smart-campaign-composer/internal/presentation/httpapi"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.LoadAPI(os.Environ())
	if err != nil {
		return err
	}
	ctx, stop := bootstrap.SignalContext()
	defer stop()
	shared, err := bootstrap.Open(ctx, "api", cfg.Base, os.Stdout)
	if err != nil {
		return err
	}
	defer shared.Close()
	stopInternal, err := bootstrap.StartInternal(ctx, cfg.InternalAddr, shared.Telemetry.Metrics, shared.Pool.Ping)
	if err != nil {
		return err
	}
	defer stopInternal()

	policy := domain.ContentPolicy{AllowedDomains: cfg.AllowedDomains}
	app := httpapi.New(httpapi.Options{
		Log: shared.Log, IsLiveMode: cfg.LiveMode,
		Composer:  composer.New(shared.DB, shared.Log, !cfg.LiveMode),
		Reader:    campaign.NewReader(shared.DB),
		Campaigns: campaign.New(shared.DB, policy, shared.Log),
		Live:      campaign.NewLive(shared.DB, shared.Log, campaign.DefaultLiveTimings),
		Feed:      composer.NewFeed(valkey.NewDrafts(shared.Valkey), shared.Log),
		Canceller: delivery.NewCanceller(shared.DB, shared.Log),
		Inbox:     delivery.NewInbox(shared.DB, shared.Log), WebhookSecret: cfg.WebhookSecret.Reveal(),
		Policy: policy, ButtonURL: cfg.ButtonURL,
		OwnerLimit: cfg.OwnerRateLimit, IPLimit: cfg.IPRateLimit,
	})
	shared.Log.Info("api is ready")
	return bootstrap.Run(ctx, httpapi.Listen(app, cfg.HTTPAddr), delivery.NewMonitor(shared.DB, shared.Log).MonitorBacklog)
}
