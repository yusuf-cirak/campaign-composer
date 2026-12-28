package gate

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"go.uber.org/zap"
)

type killAnswer struct {
	Containers []string  `json:"containers"`
	ReopenAt   time.Time `json:"reopen_at"`
}

type statusAnswer struct {
	IsDockerAvailable bool              `json:"is_docker_available"`
	Containers        []containerStatus `json:"containers"`
}

func (g *Gate) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /kill", g.handleKill)
	mux.HandleFunc("POST /open", g.handleOpen)
	mux.HandleFunc("GET /status", g.handleStatus)
	// The private network is the main guard. On Linux a browser on the same computer can still reach a
	// container by its address, so requests from web pages are refused. A page whose own name was pointed
	// at that address passes the origin check, but not the check of the name.
	return onlyByName(http.NewCrossOriginProtection().Handler(mux))
}

// onlyByName serves requests that call the gate by its name in Compose.
func onlyByName(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if name, _, _ := strings.Cut(r.Host, ":"); name != "gate" {
			http.Error(w, "unknown host", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// Serve answers until ctx ends.
func (g *Gate) Serve(ctx context.Context) error {
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", g.cfg.HTTPAddr)
	if err != nil {
		return fmt.Errorf("listening on %s: %w", g.cfg.HTTPAddr, err)
	}
	server := &http.Server{Handler: g.handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second}
	defer context.AfterFunc(ctx, func() { _ = server.Close() })()
	if err := server.Serve(listener); ctx.Err() == nil {
		return fmt.Errorf("serving http: %w", err)
	}
	return nil
}

func (g *Gate) handleKill(w http.ResponseWriter, r *http.Request) {
	const maxBody = 1 << 10
	var t target
	err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, maxBody), &t, json.RejectUnknownMembers(true))
	if err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	// A caller that leaves must not stop the work halfway. The Docker client has its own time limit.
	ids, reopenAt, err := g.kill(context.WithoutCancel(r.Context()), t)
	if err != nil {
		g.refuse(w, err)
		return
	}
	writeJSON(w, killAnswer{Containers: ids, ReopenAt: reopenAt})
}

func (g *Gate) handleOpen(w http.ResponseWriter, r *http.Request) {
	if err := g.openAll(context.WithoutCancel(r.Context())); err != nil {
		g.refuse(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleStatus answers 200 without Docker too: that is a normal way to run the application.
func (g *Gate) handleStatus(w http.ResponseWriter, r *http.Request) {
	containers, err := g.status(r.Context())
	if err != nil {
		g.log.Debug("docker is not available", zap.Error(err))
		writeJSON(w, statusAnswer{Containers: []containerStatus{}})
		return
	}
	writeJSON(w, statusAnswer{IsDockerAvailable: true, Containers: containers})
}

func (g *Gate) refuse(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errNotAllowed):
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
	case errors.Is(err, errNotRunning):
		http.Error(w, err.Error(), http.StatusConflict)
	default:
		g.log.Warn("docker request failed", zap.Error(err))
		http.Error(w, "docker is not available", http.StatusServiceUnavailable)
	}
}

func writeJSON(w http.ResponseWriter, body any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, body)
}
