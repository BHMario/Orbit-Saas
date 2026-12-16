package middleware

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/BHMario/orbit/internal/http/response"
)

func TestSecurityHeaders(t *testing.T) {
	okHandler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	t.Run("development omits HSTS", func(t *testing.T) {
		rec := httptest.NewRecorder()
		SecurityHeaders(false)(okHandler).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

		expected := map[string]string{
			"X-Content-Type-Options":     "nosniff",
			"X-Frame-Options":            "DENY",
			"Referrer-Policy":            "strict-origin-when-cross-origin",
			"Cross-Origin-Opener-Policy": "same-origin",
		}
		for k, v := range expected {
			if got := rec.Header().Get(k); got != v {
				t.Errorf("%s = %q, want %q", k, got, v)
			}
		}
		if rec.Header().Get("Content-Security-Policy") == "" {
			t.Error("expected Content-Security-Policy header")
		}
		if rec.Header().Get("Strict-Transport-Security") != "" {
			t.Error("did not expect HSTS in non-production")
		}
	})

	t.Run("production sets HSTS", func(t *testing.T) {
		rec := httptest.NewRecorder()
		SecurityHeaders(true)(okHandler).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

		if got := rec.Header().Get("Strict-Transport-Security"); got == "" {
			t.Error("expected Strict-Transport-Security header in production")
		}
	})
}

func TestTimeout_AttachesDeadline(t *testing.T) {
	var hasDeadline bool
	handler := Timeout(2 * time.Second)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, hasDeadline = r.Context().Deadline()
		w.WriteHeader(http.StatusOK)
	}))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if !hasDeadline {
		t.Error("expected context deadline to be set")
	}
}

func TestCORS(t *testing.T) {
	allowed := []string{"https://app.orbit.test", "*"}
	handler := RequestID(CORS(allowed)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})))

	t.Run("allowed origin receives allow headers", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/", nil)
		req.Header.Set("Origin", "https://app.orbit.test")
		rec := httptest.NewRecorder()

		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Errorf("status = %d, want 200", rec.Code)
		}
		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "https://app.orbit.test" {
			t.Errorf("Access-Control-Allow-Origin = %q, want https://app.orbit.test", got)
		}
		if got := rec.Header().Get("Access-Control-Allow-Credentials"); got != "true" {
			t.Errorf("Access-Control-Allow-Credentials = %q, want true", got)
		}
		if got := rec.Header().Get("Vary"); got == "" {
			t.Error("expected Vary header")
		}
	})

	t.Run("allowed preflight returns 204", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodOptions, "/api/v1/tasks", nil)
		req.Header.Set("Origin", "https://app.orbit.test")
		req.Header.Set("Access-Control-Request-Method", "POST")
		rec := httptest.NewRecorder()

		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusNoContent {
			t.Errorf("status = %d, want 204", rec.Code)
		}
		if rec.Header().Get("Access-Control-Allow-Methods") == "" {
			t.Error("expected Access-Control-Allow-Methods")
		}
	})

	t.Run("disallowed origin receives no allow headers", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/", nil)
		req.Header.Set("Origin", "https://evil.example")
		rec := httptest.NewRecorder()

		handler.ServeHTTP(rec, req)

		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
			t.Errorf("expected empty Access-Control-Allow-Origin, got %q", got)
		}
	})

	t.Run("disallowed preflight returns 403", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodOptions, "/api/v1/tasks", nil)
		req.Header.Set("Origin", "https://evil.example")
		req.Header.Set("Access-Control-Request-Method", "POST")
		rec := httptest.NewRecorder()

		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusForbidden {
			t.Errorf("status = %d, want 403", rec.Code)
		}
		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
			t.Errorf("expected empty Access-Control-Allow-Origin, got %q", got)
		}
	})

	t.Run("wildcard origin is never accepted", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/", nil)
		req.Header.Set("Origin", "*")
		rec := httptest.NewRecorder()

		handler.ServeHTTP(rec, req)

		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
			t.Errorf("wildcard origin should not be echoed, got %q", got)
		}
	})
}

func TestOriginValidation(t *testing.T) {
	handler := RequestID(OriginValidation([]string{"https://app.orbit.test"})(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})))

	tests := []struct {
		name       string
		method     string
		headers    map[string]string
		wantStatus int
	}{
		{
			name:       "GET ignores untrusted origin",
			method:     http.MethodGet,
			headers:    map[string]string{"Origin": "https://evil.example"},
			wantStatus: http.StatusOK,
		},
		{
			name:       "POST with allowed origin passes",
			method:     http.MethodPost,
			headers:    map[string]string{"Origin": "https://app.orbit.test"},
			wantStatus: http.StatusOK,
		},
		{
			name:       "POST with untrusted origin fails 403",
			method:     http.MethodPost,
			headers:    map[string]string{"Origin": "https://evil.example"},
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "PATCH with Sec-Fetch-Site cross-site fails 403",
			method:     http.MethodPatch,
			headers:    map[string]string{"Sec-Fetch-Site": "cross-site"},
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "DELETE with untrusted referer fails 403",
			method:     http.MethodDelete,
			headers:    map[string]string{"Referer": "https://evil.example/form"},
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "POST with allowed referer passes",
			method:     http.MethodPost,
			headers:    map[string]string{"Referer": "https://app.orbit.test/projects/1"},
			wantStatus: http.StatusOK,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, "/api/v1/projects", nil)
			for k, v := range tt.headers {
				req.Header.Set(k, v)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
		})
	}
}

type failingRateLimiter struct{}

func (failingRateLimiter) Allow(_ context.Context, _ string) (RateLimitDecision, error) {
	return RateLimitDecision{}, errors.New("backend unavailable")
}

func TestMemoryRateLimiter_AndMiddleware(t *testing.T) {
	current := time.Date(2026, 12, 16, 15, 0, 0, 0, time.UTC)
	limiter := NewMemoryRateLimiter(2, time.Minute)
	limiter.now = func() time.Time { return current }
	limiter.lastCleanup = current

	handler := RequestID(RateLimit(limiter, ClientIPKey(false), nil)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})))

	for i := 1; i <= 2; i++ {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/", nil)
		req.RemoteAddr = "192.0.2.10:12345"
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("request %d status = %d, want 200", i, rec.Code)
		}
	}

	// 3rd request from same IP should be rate limited (even with spoofed X-Forwarded-For).
	reqBlocked := httptest.NewRequest(http.MethodGet, "/api/v1/", nil)
	reqBlocked.RemoteAddr = "192.0.2.10:54321"
	reqBlocked.Header.Set("X-Forwarded-For", "198.51.100.99")
	recBlocked := httptest.NewRecorder()
	handler.ServeHTTP(recBlocked, reqBlocked)

	if recBlocked.Code != http.StatusTooManyRequests {
		t.Fatalf("blocked request status = %d, want 429", recBlocked.Code)
	}
	if recBlocked.Header().Get("Retry-After") == "" {
		t.Error("expected Retry-After header on 429")
	}

	var env response.ErrorEnvelope
	if err := json.Unmarshal(recBlocked.Body.Bytes(), &env); err != nil {
		t.Fatalf("failed to decode ErrorEnvelope: %v", err)
	}
	if env.Error.Code != "rate_limited" {
		t.Errorf("error.code = %q, want rate_limited", env.Error.Code)
	}
	if env.Error.RequestID == "" {
		t.Error("expected request_id in 429 payload")
	}

	// Advance clock past window; quota resets and stale entries can be cleaned.
	current = current.Add(61 * time.Second)
	reqAfterReset := httptest.NewRequest(http.MethodGet, "/api/v1/", nil)
	reqAfterReset.RemoteAddr = "192.0.2.10:12345"
	recAfterReset := httptest.NewRecorder()
	handler.ServeHTTP(recAfterReset, reqAfterReset)
	if recAfterReset.Code != http.StatusOK {
		t.Fatalf("after reset status = %d, want 200", recAfterReset.Code)
	}
}

func TestClientIPKey_TrustProxy(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "10.0.0.1:4444"
	req.Header.Set("X-Forwarded-For", "203.0.113.5, 10.0.0.1")

	if got := ClientIPKey(false)(req); got != "10.0.0.1" {
		t.Errorf("trustProxy=false got %q, want 10.0.0.1", got)
	}
	if got := ClientIPKey(true)(req); got != "203.0.113.5" {
		t.Errorf("trustProxy=true got %q, want 203.0.113.5", got)
	}
}

func TestRateLimit_FailsOpenOnLimiterError(t *testing.T) {
	handler := RateLimit(failingRateLimiter{}, nil, nil)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want 200 on fail-open", rec.Code)
	}
}
