// Package bootstrap opens what api and worker share and runs a process until it is told to stop.
package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	valkeygo "github.com/valkey-io/valkey-go"
	"go.uber.org/zap"

	"smart-campaign-composer/internal/infrastructure/config"
	"smart-campaign-composer/internal/infrastructure/postgres"
	"smart-campaign-composer/internal/infrastructure/river"
	"smart-campaign-composer/internal/infrastructure/telemetry"
	"smart-campaign-composer/internal/infrastructure/valkey"
	"smart-campaign-composer/internal/obs"
)

// Shared holds the open resources of one process.
type Shared struct {
	Log       *zap.Logger
	Telemetry *telemetry.Telemetry
	Pool      *pgxpool.Pool
	Jobs      *river.Jobs
	DB        *postgres.DB
	Valkey    valkeygo.Client
	closers   []func()
}

// Open starts telemetry, Postgres, migrations, seed and Valkey, in that order.
func Open(ctx context.Context, service string, cfg config.Base, stdout io.Writer) (_ *Shared, err error) {
	s := &Shared{}
	defer func() {
		if err != nil {
			s.Close()
		}
	}()
	if s.Telemetry, err = telemetry.Setup(ctx, service, cfg.OTLPEndpoint, stdout); err != nil {
		return nil, err
	}
	s.Log = s.Telemetry.Log
	obs.Announce(ctx)
	s.closers = append(s.closers, func() { _ = s.Telemetry.Close(context.WithoutCancel(ctx)) })

	if s.Pool, err = postgres.Open(ctx, cfg.DatabaseURL.Reveal()); err != nil {
		return nil, err
	}
	s.closers = append(s.closers, s.Pool.Close)
	if err = postgres.Migrate(ctx, s.Pool, postgres.Seed); err != nil {
		return nil, err
	}
	if s.Jobs, err = river.NewJobs(s.Pool); err != nil {
		return nil, err
	}
	s.DB = postgres.New(s.Pool, s.Jobs, s.Log)
	if s.Valkey, err = valkey.Open(cfg.ValkeyAddr, s.Log); err != nil {
		return nil, err
	}
	s.closers = append(s.closers, s.Valkey.Close)
	return s, nil
}

// Close releases everything in reverse order, telemetry last.
func (s *Shared) Close() {
	for i := len(s.closers) - 1; i >= 0; i-- {
		s.closers[i]()
	}
	s.closers = nil
}

// Component runs until ctx ends and then returns after cleaning up.
type Component func(ctx context.Context) error

// SignalContext ends when the process is asked to stop.
func SignalContext() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
}

// Run stops all components when the first one returns or parent ends, and waits for all of them.
func Run(parent context.Context, components ...Component) error {
	ctx, cancel := context.WithCancelCause(parent)
	defer cancel(nil)
	var (
		wg       sync.WaitGroup
		mu       sync.Mutex
		failures []error
	)
	for _, run := range components {
		wg.Go(func() {
			err := run(ctx)
			if err == nil && ctx.Err() == nil {
				err = errors.New("a component stopped early")
			}
			if err != nil {
				mu.Lock()
				failures = append(failures, err)
				mu.Unlock()
				cancel(err)
			}
		})
	}
	wg.Wait()
	return errors.Join(failures...)
}

// StartInternal serves health checks and metrics on a port that the web server never exposes. It keeps
// answering "not ready" while the process drains, until stop is called. A nil ready means the process
// depends on nothing.
func StartInternal(
	ctx context.Context, addr string, metrics http.Handler, ready func(context.Context) error,
) (stop func(), err error) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /livez", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		const patience = 2 * time.Second
		checkCtx, cancel := context.WithTimeout(r.Context(), patience)
		defer cancel()
		if ctx.Err() != nil || (ready != nil && ready(checkCtx) != nil) {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	})
	mux.Handle("GET /metrics", metrics)
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("listening on %s: %w", addr, err)
	}
	server := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	var wg sync.WaitGroup
	wg.Go(func() { _ = server.Serve(listener) })
	return func() {
		_ = server.Close()
		wg.Wait()
	}, nil
}
