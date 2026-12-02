package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/BHMario/orbit/internal/config"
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

func TestNotFound_Returns404(t *testing.T) {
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

	body, _ := io.ReadAll(resp.Body)
	if len(body) == 0 {
		t.Error("expected error body, got empty")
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
