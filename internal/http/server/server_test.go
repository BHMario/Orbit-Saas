package server

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/BHMario/orbit/internal/config"
	"github.com/BHMario/orbit/internal/http/response"
)

type stubReadinessChecker struct {
	err error
}

func (s stubReadinessChecker) Ping(_ context.Context) error {
	return s.err
}

func testConfig() *config.Config {
	return &config.Config{
		AppEnv:       "test",
		AppName:      "orbit-test",
		HTTPAddr:     ":0",
		PublicAppURL: "http://localhost:5173",
		APIBaseURL:   "http://localhost:8080/api/v1",
		LogLevel:     "error",
	}
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
}

func TestHealthLive_ReturnsOK(t *testing.T) {
	r := Router(testConfig(), testLogger(), stubReadinessChecker{})
	srv := httptest.NewServer(r)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/health/live")
	if err != nil {
		t.Fatalf("GET /health/live failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}

	var body map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("failed to decode body: %v", err)
	}
	if body["status"] != "ok" {
		t.Errorf("body.status = %q, want %q", body["status"], "ok")
	}
}

func TestHealthReady_ReturnsOK(t *testing.T) {
	r := Router(testConfig(), testLogger(), stubReadinessChecker{})
	srv := httptest.NewServer(r)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/health/ready")
	if err != nil {
		t.Fatalf("GET /health/ready failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}

	var body map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("failed to decode body: %v", err)
	}
	if body["status"] != "ok" {
		t.Errorf("body.status = %q, want %q", body["status"], "ok")
	}
}

func TestHealthReady_ReturnsServiceUnavailableOnDBFailure(t *testing.T) {
	tests := []struct {
		name    string
		checker stubReadinessChecker
		useNil  bool
	}{
		{
			name:    "ping error",
			checker: stubReadinessChecker{err: errors.New("connection refused")},
		},
		{
			name:   "nil checker",
			useNil: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var r http.Handler
			if tt.useNil {
				r = Router(testConfig(), testLogger(), nil)
			} else {
				r = Router(testConfig(), testLogger(), tt.checker)
			}

			srv := httptest.NewServer(r)
			defer srv.Close()

			resp, err := http.Get(srv.URL + "/health/ready")
			if err != nil {
				t.Fatalf("GET /health/ready failed: %v", err)
			}
			defer resp.Body.Close()

			if resp.StatusCode != http.StatusServiceUnavailable {
				t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusServiceUnavailable)
			}

			var body map[string]string
			if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
				t.Fatalf("failed to decode body: %v", err)
			}
			if body["status"] != "unavailable" {
				t.Errorf("body.status = %q, want %q", body["status"], "unavailable")
			}
		})
	}
}

func TestAPIV1Root_ReturnsAppInfo(t *testing.T) {
	r := Router(testConfig(), testLogger(), stubReadinessChecker{})
	srv := httptest.NewServer(r)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/v1/")
	if err != nil {
		t.Fatalf("GET /api/v1/ failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}

	var body map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("failed to decode body: %v", err)
	}
	if body["name"] != "orbit-test" {
		t.Errorf("body.name = %q, want %q", body["name"], "orbit-test")
	}
}

func TestNotFound_Returns404WithErrorEnvelope(t *testing.T) {
	r := Router(testConfig(), testLogger(), stubReadinessChecker{})
	srv := httptest.NewServer(r)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/nonexistent")
	if err != nil {
		t.Fatalf("GET /nonexistent failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusNotFound)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/json; charset=utf-8" {
		t.Errorf("Content-Type = %q, want application/json; charset=utf-8", ct)
	}

	var env response.ErrorEnvelope
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		t.Fatalf("failed to decode ErrorEnvelope: %v", err)
	}
	if env.Error.Code != "not_found" {
		t.Errorf("error.code = %q, want not_found", env.Error.Code)
	}
	if env.Error.RequestID == "" || env.Error.RequestID != resp.Header.Get("X-Request-ID") {
		t.Errorf("error.request_id = %q, header = %q", env.Error.RequestID, resp.Header.Get("X-Request-ID"))
	}
}

func TestMethodNotAllowed_Returns405WithErrorEnvelope(t *testing.T) {
	r := Router(testConfig(), testLogger(), stubReadinessChecker{})
	srv := httptest.NewServer(r)
	defer srv.Close()

	resp, err := http.Post(srv.URL+"/health/live", "application/json", nil)
	if err != nil {
		t.Fatalf("POST /health/live failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusMethodNotAllowed)
	}

	var env response.ErrorEnvelope
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		t.Fatalf("failed to decode ErrorEnvelope: %v", err)
	}
	if env.Error.Code != "method_not_allowed" {
		t.Errorf("error.code = %q, want method_not_allowed", env.Error.Code)
	}
	if env.Error.RequestID == "" {
		t.Error("expected non-empty error.request_id")
	}
}

func TestRequestID_IsPresent(t *testing.T) {
	r := Router(testConfig(), testLogger(), stubReadinessChecker{})
	srv := httptest.NewServer(r)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/health/live")
	if err != nil {
		t.Fatalf("GET /health/live failed: %v", err)
	}
	defer resp.Body.Close()

	requestID := resp.Header.Get("X-Request-ID")
	if requestID == "" {
		t.Error("expected X-Request-ID header, got empty")
	}
}

func TestContentType_IsJSON(t *testing.T) {
	r := Router(testConfig(), testLogger(), stubReadinessChecker{})
	srv := httptest.NewServer(r)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/health/live")
	if err != nil {
		t.Fatalf("GET /health/live failed: %v", err)
	}
	defer resp.Body.Close()

	ct := resp.Header.Get("Content-Type")
	expected := "application/json; charset=utf-8"
	if ct != expected {
		t.Errorf("Content-Type = %q, want %q", ct, expected)
	}
}
