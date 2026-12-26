// Command api serves the HTTP API, the live stream and the provider's webhook.
package main

import (
	"fmt"
	"os"

	"smart-campaign-composer/internal/infrastructure/bootstrap"
	"smart-campaign-composer/internal/infrastructure/config"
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

	app := httpapi.New(httpapi.Options{Log: shared.Log, IsLiveMode: cfg.LiveMode})
	shared.Log.Info("api is ready")
	return bootstrap.Run(ctx, httpapi.Listen(app, cfg.HTTPAddr))
}
