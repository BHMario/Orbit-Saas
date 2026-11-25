// Package response provides consistent JSON response helpers for the HTTP API.
package response

import (
	"encoding/json"
	"log/slog"
	"net/http"
)

// JSON writes a JSON response with the given status code and payload.
func JSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)

	if data == nil {
		return
	}

	if err := json.NewEncoder(w).Encode(data); err != nil {
		slog.Error("failed to encode JSON response", "error", err)
	}
}

// Error writes a JSON error response following the standard error schema.
func Error(w http.ResponseWriter, status int, code string, message string, requestID string) {
	payload := map[string]any{
		"error": map[string]any{
			"code":       code,
			"message":    message,
			"request_id": requestID,
		},
	}
	JSON(w, status, payload)
}

// Health is a simple health response payload.
type Health struct {
	Status string `json:"status"`
}
