// Package server assembles the HTTP server with its router, middleware and handlers.
package server

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/BHMario/orbit/internal/config"
	"github.com/BHMario/orbit/internal/http/handlers"
	"github.com/BHMario/orbit/internal/http/middleware"
	"github.com/BHMario/orbit/internal/http/request"
	"github.com/BHMario/orbit/internal/http/response"
)

const (
	defaultReadHeaderTimeout = 10 * time.Second
	defaultReadTimeout       = 15 * time.Second
	defaultWriteTimeout      = 30 * time.Second
	defaultIdleTimeout       = 60 * time.Second
)

// Dependencies groups handler dependencies injected into the HTTP server.
type Dependencies struct {
	Readiness handlers.ReadinessChecker
	Auth      *handlers.AuthHandler
}

// New creates and returns a configured *http.Server ready to ListenAndServe.
func New(cfg *config.Config, logger *slog.Logger, deps Dependencies) *http.Server {
	r := newRouter(cfg, logger, deps)

	readTimeout := cfg.HTTPReadTimeout
	if readTimeout <= 0 {
		readTimeout = defaultReadTimeout
	}
	writeTimeout := cfg.HTTPWriteTimeout
	if writeTimeout <= 0 {
		writeTimeout = defaultWriteTimeout
	}
	idleTimeout := cfg.HTTPIdleTimeout
	if idleTimeout <= 0 {
		idleTimeout = defaultIdleTimeout
	}

	return &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           r,
		ReadHeaderTimeout: defaultReadHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}
}

// newRouter builds the chi router with all middleware and routes.
func newRouter(cfg *config.Config, logger *slog.Logger, deps Dependencies) http.Handler {
	r := chi.NewRouter()

	maxBodyBytes := cfg.MaxBodyBytes
	if maxBodyBytes <= 0 {
		maxBodyBytes = request.DefaultMaxBodyBytes
	}

	// --- Global middleware ---
	r.Use(middleware.RequestID)
	r.Use(middleware.SecurityHeaders(cfg.IsProduction()))
	r.Use(middleware.CORS(cfg.CORSAllowedOrigins))
	r.Use(middleware.Logger(logger))
	r.Use(middleware.Recoverer(logger))
	r.Use(middleware.Timeout(cfg.HTTPRequestTimeout))
	r.Use(middleware.MaxBodyBytes(maxBodyBytes))

	// --- Health endpoints (outside /api/v1, no auth or rate limit required) ---
	r.Get("/health/live", handlers.HealthLive())
	r.Get("/health/ready", handlers.HealthReady(deps.Readiness, logger))

	// --- API v1 routes ---
	r.Route("/api/v1", func(r chi.Router) {
		if cfg.RateLimitEnabled {
			limiter := middleware.NewMemoryRateLimiter(cfg.RateLimitRequests, cfg.RateLimitWindow)
			r.Use(middleware.RateLimit(limiter, middleware.ClientIPKey(cfg.TrustProxyHeaders), logger))
		}
		r.Use(middleware.OriginValidation(cfg.CORSAllowedOrigins))

		r.Get("/", func(w http.ResponseWriter, _ *http.Request) {
			response.JSON(w, http.StatusOK, map[string]string{
				"name":    cfg.AppName,
				"version": "0.0.0",
			})
		})

		if deps.Auth != nil {
			r.Route("/auth", func(r chi.Router) {
				r.Post("/register", deps.Auth.Register())
				r.Post("/login", deps.Auth.Login())
			})
		}
	})

	// --- Not found / method not allowed ---
	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		response.Error(
			w,
			http.StatusNotFound,
			"not_found",
			"The requested resource was not found.",
			response.GetRequestID(r.Context()),
		)
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		response.Error(
			w,
			http.StatusMethodNotAllowed,
			"method_not_allowed",
			"Method not allowed.",
			response.GetRequestID(r.Context()),
		)
	})

	return r
}

// Router returns just the router for testing purposes.
func Router(cfg *config.Config, logger *slog.Logger, deps Dependencies) http.Handler {
	return newRouter(cfg, logger, deps)
}
