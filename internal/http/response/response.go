// Package response provides consistent JSON response helpers and domain error mapping
// for the HTTP API.
package response

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/BHMario/orbit/internal/apperror"
)

type contextKey string

const requestIDContextKey contextKey = "request_id"

// WithRequestID returns a copy of ctx carrying the given request ID.
func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDContextKey, id)
}

// GetRequestID extracts the request ID from ctx. Returns empty string if unset.
func GetRequestID(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	if id, ok := ctx.Value(requestIDContextKey).(string); ok {
		return id
	}
	return ""
}

// ErrorEnvelope is the standard top-level JSON error payload.
type ErrorEnvelope struct {
	Error ErrorBody `json:"error"`
}

// ErrorBody describes a safe, structured API error.
type ErrorBody struct {
	Code      string            `json:"code"`
	Message   string            `json:"message"`
	Fields    map[string]string `json:"fields,omitempty"`
	RequestID string            `json:"request_id"`
}

// Health is a simple health response payload.
type Health struct {
	Status string `json:"status"`
}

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

// NoContent writes a 204 No Content response with no body.
func NoContent(w http.ResponseWriter) {
	w.WriteHeader(http.StatusNoContent)
}

// Error writes a JSON error response following the standard error schema.
func Error(w http.ResponseWriter, status int, code string, message string, requestID string) {
	ErrorWithFields(w, status, code, message, nil, requestID)
}

// ErrorWithFields writes a JSON error response including optional per-field validation errors.
func ErrorWithFields(w http.ResponseWriter, status int, code string, message string, fields map[string]string, requestID string) {
	payload := ErrorEnvelope{
		Error: ErrorBody{
			Code:      code,
			Message:   message,
			Fields:    fields,
			RequestID: requestID,
		},
	}
	JSON(w, status, payload)
}

// WriteError maps err to an HTTP status code and safe JSON error payload.
// Internal (500) errors are logged with context but never leak details or stack traces.
func WriteError(w http.ResponseWriter, r *http.Request, logger *slog.Logger, err error) {
	if err == nil {
		return
	}

	var requestID, method, path string
	if r != nil {
		requestID = GetRequestID(r.Context())
		method = r.Method
		if r.URL != nil {
			path = r.URL.Path
		}
	}

	var appErr *apperror.Error
	if errors.As(err, &appErr) {
		status := httpStatusForKind(appErr.Kind)
		if status >= http.StatusInternalServerError {
			logInternalError(logger, method, path, requestID, err)
			Error(w, http.StatusInternalServerError, "internal_error", "An unexpected error occurred.", requestID)
			return
		}

		ErrorWithFields(w, status, appErr.Code, appErr.Message, appErr.Fields, requestID)
		return
	}

	// Unrecognized errors always map to a safe 500 response.
	logInternalError(logger, method, path, requestID, err)
	Error(w, http.StatusInternalServerError, "internal_error", "An unexpected error occurred.", requestID)
}

func httpStatusForKind(kind apperror.Kind) int {
	switch kind {
	case apperror.KindBadRequest:
		return http.StatusBadRequest
	case apperror.KindUnauthorized:
		return http.StatusUnauthorized
	case apperror.KindForbidden:
		return http.StatusForbidden
	case apperror.KindNotFound:
		return http.StatusNotFound
	case apperror.KindConflict:
		return http.StatusConflict
	case apperror.KindPayloadTooLarge:
		return http.StatusRequestEntityTooLarge
	case apperror.KindValidation:
		return http.StatusUnprocessableEntity
	case apperror.KindRateLimited:
		return http.StatusTooManyRequests
	default:
		return http.StatusInternalServerError
	}
}

func logInternalError(logger *slog.Logger, method, path, requestID string, err error) {
	if logger == nil {
		logger = slog.Default()
	}
	logger.Error("request failed with internal error",
		"error", err,
		"method", method,
		"path", path,
		"request_id", requestID,
	)
}
