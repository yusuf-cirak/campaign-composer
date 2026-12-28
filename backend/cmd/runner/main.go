// Command runner runs the scenario mode: it breaks the system on purpose and proves that its promises hold.
package main

import (
	"context"
	"fmt"
	"os"

	"smart-campaign-composer/internal/infrastructure/bootstrap"
	"smart-campaign-composer/internal/infrastructure/config"
	"smart-campaign-composer/internal/infrastructure/telemetry"
	"smart-campaign-composer/internal/scenario"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.LoadRunner(os.Environ())
	if err != nil {
		return err
	}
	ctx, stop := bootstrap.SignalContext()
	defer stop()
	tel, err := telemetry.Setup(ctx, "runner", cfg.OTLPEndpoint, os.Stdout)
	if err != nil {
		return err
	}
	defer func() { _ = tel.Close(context.WithoutCancel(ctx)) }()
	stopInternal, err := bootstrap.StartInternal(ctx, cfg.InternalAddr, tel.Metrics, nil)
	if err != nil {
		return err
	}
	defer stopInternal()
	r, err := scenario.New(ctx, cfg, tel.Log)
	if err != nil {
		return err
	}
	defer r.Close()
	return bootstrap.Run(ctx, r.Serve, r.ServeAI, r.Play)
}
