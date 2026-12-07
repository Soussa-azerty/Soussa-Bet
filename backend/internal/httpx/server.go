// Package httpx is the HTTP layer every handler shares: server timeouts, middleware, host routing and the
// error body.
package httpx

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"time"

	"soussabet/backend/internal/config"
)

// ReadyCheck reports whether a dependency (the database, later the settings) is usable.
type ReadyCheck func(context.Context) error

// NewServer builds the API server: one handler per hostname, the shared middleware, and /healthz + /readyz.
func NewServer(cfg config.Config, player, office, hooks http.Handler, checks ...ReadyCheck) *http.Server {
	return &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           newHandler(cfg, slog.Default(), player, office, hooks, checks...),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second, // SSE handlers lift it per request with http.ResponseController
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    16 << 10,
		ErrorLog:          slog.NewLogLogger(slog.Default().Handler(), slog.LevelWarn),
	}
}

// newHandler chains request ID → telemetry → recover → client IP → access log → body limit → routes.
func newHandler(cfg config.Config, log *slog.Logger, player, office, hooks http.Handler, checks ...ReadyCheck) http.Handler {
	mux := http.NewServeMux()
	// Health endpoints answer on any host: container health checks call localhost.
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(w, "ok")
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := ready(ctx, checks); err != nil {
			log.Warn("not ready", "error", err.Error(), "request_id", RequestID(r.Context()))
			WriteProblem(w, http.StatusServiceUnavailable, "NOT_READY", "The service isn't ready.", nil)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(w, "ready")
	})
	mux.Handle("/", hostRouter(cfg, player, office, hooks))
	observeReadiness(checks)

	var h http.Handler = mux
	h = withBodyLimit(h)
	h = withAccessLog(log, h)
	h = withClientIP(cfg.TrustCloudflare, h)
	h = withRecover(log, h)
	h = withTelemetry(h)
	return withRequestID(h)
}
