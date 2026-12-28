// Command mock-provider imitates an SMS and email provider.
package main

import (
	"fmt"
	"os"

	"smart-campaign-composer/internal/infrastructure/bootstrap"
	"smart-campaign-composer/internal/infrastructure/config"
	"smart-campaign-composer/internal/infrastructure/telemetry"
	"smart-campaign-composer/internal/mockprovider"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.LoadMockProvider(os.Environ())
	if err != nil {
		return err
	}
	ctx, stop := bootstrap.SignalContext()
	defer stop()
	tel, err := telemetry.Setup(ctx, "mock-provider", cfg.OTLPEndpoint, os.Stdout)
	if err != nil {
		return err
	}
	defer func() { _ = tel.Close(ctx) }()
	stopInternal, err := bootstrap.StartInternal(ctx, cfg.InternalAddr, tel.Metrics, nil)
	if err != nil {
		return err
	}
	defer stopInternal()
	provider := mockprovider.New(cfg, tel.Log)
	return bootstrap.Run(ctx, provider.Run, provider.ServeAdmin)
}
