// Package server assembles the HTTP server with its router, middleware and handlers.
package server

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/BHMario/orbit/internal/config"
	"github.com/BHMario/orbit/internal/http/handlers"
	"github.com/BHMario/orbit/internal/http/middleware"
)

// New creates and returns a configured *http.Server ready to ListenAndServe.
func New(cfg *config.Config, logger *slog.Logger, readiness handlers.ReadinessChecker) *http.Server {
	r := newRouter(cfg, logger, readiness)

	return &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           r,
		ReadHeaderTimeout: 10 * 1_000_000_000, // 10s in nanoseconds
	}
}

// newRouter builds the chi router with all middleware and routes.
func newRouter(cfg *config.Config, logger *slog.Logger, readiness handlers.ReadinessChecker) http.Handler {
	r := chi.NewRouter()

	// --- Global middleware ---
	r.Use(middleware.RequestID)
	r.Use(middleware.Logger(logger))
	r.Use(middleware.Recoverer(logger))

	// --- Health endpoints (outside /api/v1, no auth required) ---
	r.Get("/health/live", handlers.HealthLive())
	r.Get("/health/ready", handlers.HealthReady(readiness, logger))

	// --- API v1 routes ---
	r.Route("/api/v1", func(r chi.Router) {
		// Placeholder — routes will be added in future commits.
		r.Get("/", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"name":"` + cfg.AppName + `","version":"0.0.0"}`))
		})
	})

	// --- Not found / method not allowed ---
	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		requestID := middleware.GetRequestID(r.Context())
		http.Error(w, `{"error":{"code":"not_found","message":"The requested resource was not found.","request_id":"`+requestID+`"}}`, http.StatusNotFound)
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		requestID := middleware.GetRequestID(r.Context())
		http.Error(w, `{"error":{"code":"method_not_allowed","message":"Method not allowed.","request_id":"`+requestID+`"}}`, http.StatusMethodNotAllowed)
	})

	return r
}

// Router returns just the router for testing purposes.
func Router(cfg *config.Config, logger *slog.Logger, readiness handlers.ReadinessChecker) http.Handler {
	return newRouter(cfg, logger, readiness)
}
