package response

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/BHMario/orbit/internal/apperror"
)

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
}

func TestWriteError_StatusMappingAndContract(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
		wantField  string
	}{
		{
			name:       "400 bad request",
			err:        apperror.BadRequest("invalid_json", "Malformed JSON request body."),
			wantStatus: http.StatusBadRequest,
			wantCode:   "invalid_json",
		},
		{
			name:       "401 unauthorized",
			err:        apperror.Unauthorized("", ""),
			wantStatus: http.StatusUnauthorized,
			wantCode:   "unauthorized",
		},
		{
			name:       "403 forbidden",
			err:        apperror.Forbidden("", ""),
			wantStatus: http.StatusForbidden,
			wantCode:   "forbidden",
		},
		{
			name:       "404 not found",
			err:        apperror.NotFound("task_not_found", "Task not found."),
			wantStatus: http.StatusNotFound,
			wantCode:   "task_not_found",
		},
		{
			name:       "409 conflict",
			err:        apperror.Conflict("version_conflict", "Task was updated by another user."),
			wantStatus: http.StatusConflict,
			wantCode:   "version_conflict",
		},
		{
			name:       "413 payload too large",
			err:        apperror.PayloadTooLarge(""),
			wantStatus: http.StatusRequestEntityTooLarge,
			wantCode:   "payload_too_large",
		},
		{
			name:       "422 validation error",
			err:        apperror.Validation("Hay campos que requieren atención.", map[string]string{"title": "El título es obligatorio."}),
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "validation_error",
			wantField:  "title",
		},
		{
			name:       "429 rate limited",
			err:        apperror.RateLimited(""),
			wantStatus: http.StatusTooManyRequests,
			wantCode:   "rate_limited",
		},
		{
			name:       "500 wrapped internal error hides details",
			err:        apperror.Internal(errors.New("sql: connection refused at 10.0.0.5:5432\ngoroutine 1 [running]:")),
			wantStatus: http.StatusInternalServerError,
			wantCode:   "internal_error",
		},
		{
			name:       "500 unknown error hides details",
			err:        errors.New("secret-db-password leaked in raw error\ngoroutine 42 [running]:"),
			wantStatus: http.StatusInternalServerError,
			wantCode:   "internal_error",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/v1/tasks", nil)
			req = req.WithContext(WithRequestID(req.Context(), "req-abc-123"))
			rec := httptest.NewRecorder()

			WriteError(rec, req, testLogger(), tt.err)

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}

			ct := rec.Header().Get("Content-Type")
			if ct != "application/json; charset=utf-8" {
				t.Errorf("Content-Type = %q, want application/json; charset=utf-8", ct)
			}

			rawBody := rec.Body.String()
			if strings.Contains(rawBody, "goroutine") || strings.Contains(rawBody, "10.0.0.5") || strings.Contains(rawBody, "secret-db-password") {
				t.Fatalf("internal details or stack trace leaked in response: %s", rawBody)
			}

			var env ErrorEnvelope
			if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
				t.Fatalf("failed to decode ErrorEnvelope: %v", err)
			}
			if env.Error.Code != tt.wantCode {
				t.Errorf("error.code = %q, want %q", env.Error.Code, tt.wantCode)
			}
			if env.Error.Message == "" {
				t.Error("error.message must not be empty")
			}
			if env.Error.RequestID != "req-abc-123" {
				t.Errorf("error.request_id = %q, want %q", env.Error.RequestID, "req-abc-123")
			}
			if tt.wantField != "" && env.Error.Fields[tt.wantField] == "" {
				t.Errorf("expected field error for %q, got %+v", tt.wantField, env.Error.Fields)
			}
		})
	}
}

func TestNoContent(t *testing.T) {
	rec := httptest.NewRecorder()
	NoContent(rec)

	if rec.Code != http.StatusNoContent {
		t.Errorf("status = %d, want 204", rec.Code)
	}
	if rec.Body.Len() != 0 {
		t.Errorf("expected empty body, got %q", rec.Body.String())
	}
}
