// Command gate kills services of its own Compose project for a while and starts them again.
package main

import (
	"fmt"
	"os"

	"smart-campaign-composer/internal/gate"
	"smart-campaign-composer/internal/infrastructure/bootstrap"
	"smart-campaign-composer/internal/infrastructure/config"
	"smart-campaign-composer/internal/infrastructure/telemetry"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.LoadGate(os.Environ())
	if err != nil {
		return err
	}
	ctx, stop := bootstrap.SignalContext()
	defer stop()
	tel, err := telemetry.Setup(ctx, "gate", "", os.Stdout)
	if err != nil {
		return err
	}
	defer func() { _ = tel.Close(ctx) }()
	stopInternal, err := bootstrap.StartInternal(ctx, cfg.InternalAddr, tel.Metrics, nil)
	if err != nil {
		return err
	}
	defer stopInternal()
	g := gate.New(cfg, gate.Socket, tel.Log)
	return bootstrap.Run(ctx, g.Serve, g.Reopen)
}
