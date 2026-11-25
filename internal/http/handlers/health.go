// Package handlers contains HTTP route handlers for the Orbit API.
package handlers

import (
	"net/http"

	"github.com/BHMario/orbit/internal/http/response"
)

// HealthLive returns a 200 OK if the process is running.
// Used by orchestrators (e.g., Kubernetes liveness probe) to determine if the
// process should be restarted.
func HealthLive() http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		response.JSON(w, http.StatusOK, response.Health{Status: "ok"})
	}
}

// HealthReady returns 200 OK if the server is ready to accept traffic.
// In the future this will check database connectivity and other dependencies.
// For now it always returns ok since no dependencies are configured yet (see C07).
func HealthReady() http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		// TODO(C07): check database pool connectivity
		response.JSON(w, http.StatusOK, response.Health{Status: "ok"})
	}
}
