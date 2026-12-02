// Package handlers contains HTTP route handlers for the Orbit API.
package handlers

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/BHMario/orbit/internal/http/response"
)

const readinessPingTimeout = 2 * time.Second

// ReadinessChecker verifies that a critical dependency (such as PostgreSQL) is reachable.
type ReadinessChecker interface {
	Ping(ctx context.Context) error
}

// HealthLive returns a 200 OK if the process is running.
// Used by orchestrators (e.g., Kubernetes liveness probe) to determine if the
// process should be restarted.
func HealthLive() http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		response.JSON(w, http.StatusOK, response.Health{Status: "ok"})
	}
}

// HealthReady returns 200 OK if the server and its database dependency are ready
// to accept traffic, or 503 Service Unavailable otherwise.
func HealthReady(checker ReadinessChecker, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if checker == nil {
			response.JSON(w, http.StatusServiceUnavailable, response.Health{Status: "unavailable"})
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), readinessPingTimeout)
		defer cancel()

		if err := checker.Ping(ctx); err != nil {
			if logger != nil {
				logger.Warn("readiness check failed", "error", err)
			}
			response.JSON(w, http.StatusServiceUnavailable, response.Health{Status: "unavailable"})
			return
		}

		response.JSON(w, http.StatusOK, response.Health{Status: "ok"})
	}
}
