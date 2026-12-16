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
	"time"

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
		AppEnv:             "test",
		AppName:            "orbit-test",
		HTTPAddr:           ":0",
		PublicAppURL:       "http://localhost:5173",
		APIBaseURL:         "http://localhost:8080/api/v1",
		LogLevel:           "error",
		CORSAllowedOrigins: []string{"http://localhost:5173"},
		HTTPReadTimeout:    15 * time.Second,
		HTTPWriteTimeout:   30 * time.Second,
		HTTPIdleTimeout:    60 * time.Second,
		HTTPRequestTimeout: 25 * time.Second,
		MaxBodyBytes:       1 << 20,
		RateLimitEnabled:   true,
		RateLimitRequests:  100,
		RateLimitWindow:    time.Minute,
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

func TestServer_SecurityHeadersAndCORSIntegration(t *testing.T) {
	r := Router(testConfig(), testLogger(), stubReadinessChecker{})
	srv := httptest.NewServer(r)
	defer srv.Close()

	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Error("expected X-Content-Type-Options: nosniff")
	}
	if resp.Header.Get("X-Frame-Options") != "DENY" {
		t.Error("expected X-Frame-Options: DENY")
	}
	if resp.Header.Get("Access-Control-Allow-Origin") != "http://localhost:5173" {
		t.Errorf("Access-Control-Allow-Origin = %q", resp.Header.Get("Access-Control-Allow-Origin"))
	}
}

func TestServer_RateLimitAppliesToAPINotHealth(t *testing.T) {
	cfg := testConfig()
	cfg.RateLimitRequests = 1

	r := Router(cfg, testLogger(), stubReadinessChecker{})
	srv := httptest.NewServer(r)
	defer srv.Close()

	// Health endpoints are not rate limited.
	for range 3 {
		resp, err := http.Get(srv.URL + "/health/live")
		if err != nil {
			t.Fatalf("GET /health/live failed: %v", err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("/health/live status = %d, want 200", resp.StatusCode)
		}
	}

	// API v1 allows 1 request, then returns 429.
	first, err := http.Get(srv.URL + "/api/v1/")
	if err != nil {
		t.Fatalf("first GET /api/v1/ failed: %v", err)
	}
	first.Body.Close()
	if first.StatusCode != http.StatusOK {
		t.Fatalf("first status = %d, want 200", first.StatusCode)
	}

	second, err := http.Get(srv.URL + "/api/v1/")
	if err != nil {
		t.Fatalf("second GET /api/v1/ failed: %v", err)
	}
	defer second.Body.Close()
	if second.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("second status = %d, want 429", second.StatusCode)
	}
}

func TestNew_SetsTimeouts(t *testing.T) {
	cfg := testConfig()
	srv := New(cfg, testLogger(), stubReadinessChecker{})

	if srv.ReadTimeout != cfg.HTTPReadTimeout {
		t.Errorf("ReadTimeout = %v, want %v", srv.ReadTimeout, cfg.HTTPReadTimeout)
	}
	if srv.WriteTimeout != cfg.HTTPWriteTimeout {
		t.Errorf("WriteTimeout = %v, want %v", srv.WriteTimeout, cfg.HTTPWriteTimeout)
	}
	if srv.IdleTimeout != cfg.HTTPIdleTimeout {
		t.Errorf("IdleTimeout = %v, want %v", srv.IdleTimeout, cfg.HTTPIdleTimeout)
	}
}
