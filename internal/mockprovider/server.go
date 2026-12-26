// Package mockprovider is an SMS and email provider modelled on Twilio. It shares no code with the
// application, as a real outside service would not.
package mockprovider

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"time"

	"go.uber.org/zap"

	"smart-campaign-composer/internal/infrastructure/config"
)

// Server accepts sends and reports their results later.
type Server struct {
	cfg config.MockProvider
	log *zap.Logger
	mux *http.ServeMux
}

func New(cfg config.MockProvider, log *zap.Logger) *Server {
	return &Server{cfg: cfg, log: log, mux: http.NewServeMux()}
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.mux.ServeHTTP(w, r) }

// Run serves until ctx ends.
func (s *Server) Run(ctx context.Context) error {
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", s.cfg.HTTPAddr)
	if err != nil {
		return fmt.Errorf("listening on %s: %w", s.cfg.HTTPAddr, err)
	}
	server := &http.Server{Handler: s, ReadHeaderTimeout: 5 * time.Second}
	defer context.AfterFunc(ctx, func() { _ = server.Close() })()
	if err := server.Serve(listener); ctx.Err() == nil {
		return fmt.Errorf("serving http: %w", err)
	}
	return nil
}
