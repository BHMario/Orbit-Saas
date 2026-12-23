package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/BHMario/orbit/db/migrations"
	"github.com/BHMario/orbit/internal/apperror"
	"github.com/BHMario/orbit/internal/auth"
	"github.com/BHMario/orbit/internal/config"
	"github.com/BHMario/orbit/internal/http/handlers"
	"github.com/BHMario/orbit/internal/http/response"
	"github.com/BHMario/orbit/internal/persistence"
	"github.com/BHMario/orbit/internal/persistence/sqlcdb"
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

func testDeps() Dependencies {
	return Dependencies{Readiness: stubReadinessChecker{}}
}

func TestHealthLive_ReturnsOK(t *testing.T) {
	r := Router(testConfig(), testLogger(), testDeps())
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
	r := Router(testConfig(), testLogger(), testDeps())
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
			var deps Dependencies
			if !tt.useNil {
				deps.Readiness = tt.checker
			}
			r := Router(testConfig(), testLogger(), deps)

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
	r := Router(testConfig(), testLogger(), testDeps())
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
	r := Router(testConfig(), testLogger(), testDeps())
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
	r := Router(testConfig(), testLogger(), testDeps())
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
	r := Router(testConfig(), testLogger(), testDeps())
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
	r := Router(testConfig(), testLogger(), testDeps())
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
	r := Router(testConfig(), testLogger(), testDeps())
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

	r := Router(cfg, testLogger(), testDeps())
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
	srv := New(cfg, testLogger(), testDeps())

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

func TestServer_AuthRegisterAndLogin_IntegrationPostgreSQL(t *testing.T) {
	testURL := os.Getenv("DATABASE_TEST_URL")
	if testURL == "" {
		t.Skip("DATABASE_TEST_URL not set; skipping PostgreSQL auth HTTP integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := persistence.NewPool(ctx, persistence.PoolConfig{
		URL:            testURL,
		MaxConns:       4,
		MinConns:       1,
		ConnectTimeout: 5 * time.Second,
	})
	if err != nil {
		t.Fatalf("NewPool failed: %v", err)
	}
	defer pool.Close()

	migrator, err := persistence.NewMigrator(pool, migrations.FS)
	if err != nil {
		t.Fatalf("NewMigrator failed: %v", err)
	}
	defer func() { _ = migrator.Close() }()

	if _, err := migrator.Up(ctx); err != nil {
		t.Fatalf("migrator.Up failed: %v", err)
	}

	pwSvc, err := auth.NewPasswordService(auth.Argon2Params{
		MemoryKiB:   4096,
		Iterations:  2,
		Parallelism: 1,
		SaltLength:  16,
		KeyLength:   32,
	})
	if err != nil {
		t.Fatalf("NewPasswordService failed: %v", err)
	}

	userRepo, err := auth.NewRepository(sqlcdb.New(pool))
	if err != nil {
		t.Fatalf("NewRepository failed: %v", err)
	}

	authSvc, err := auth.NewService(userRepo, pwSvc, testLogger())
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}

	authHandler, err := handlers.NewAuthHandler(authSvc, testLogger())
	if err != nil {
		t.Fatalf("NewAuthHandler failed: %v", err)
	}

	srv := httptest.NewServer(Router(testConfig(), testLogger(), Dependencies{
		Readiness: pool,
		Auth:      authHandler,
	}))
	defer srv.Close()

	email := "c12-" + uuid.NewString() + "@example.test"
	password := "Orbit-Integration-Pass-2026!"
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM users WHERE email = $1", email)
	})

	// 1. Register user
	regBody := `{"name":"Ada Lovelace","email":"` + strings.ToUpper(email) + `","password":"` + password + `","timezone":"UTC"}`
	regResp, err := http.Post(srv.URL+"/api/v1/auth/register", "application/json", bytes.NewBufferString(regBody))
	if err != nil {
		t.Fatalf("POST /api/v1/auth/register failed: %v", err)
	}
	defer regResp.Body.Close()

	if regResp.StatusCode != http.StatusCreated {
		t.Fatalf("register status = %d, want 201", regResp.StatusCode)
	}

	var regOut handlers.AuthResponse
	if err := json.NewDecoder(regResp.Body).Decode(&regOut); err != nil {
		t.Fatalf("decode register response failed: %v", err)
	}
	if regOut.User.Email != email {
		t.Errorf("registered email = %q, want %q", regOut.User.Email, email)
	}

	// 2. Duplicate register returns 409
	dupResp, err := http.Post(srv.URL+"/api/v1/auth/register", "application/json", bytes.NewBufferString(regBody))
	if err != nil {
		t.Fatalf("duplicate register request failed: %v", err)
	}
	dupResp.Body.Close()
	if dupResp.StatusCode != http.StatusConflict {
		t.Errorf("duplicate register status = %d, want 409", dupResp.StatusCode)
	}

	// 3. Valid login returns 200
	loginBody := `{"email":"` + email + `","password":"` + password + `"}`
	loginResp, err := http.Post(srv.URL+"/api/v1/auth/login", "application/json", bytes.NewBufferString(loginBody))
	if err != nil {
		t.Fatalf("POST /api/v1/auth/login failed: %v", err)
	}
	defer loginResp.Body.Close()
	if loginResp.StatusCode != http.StatusOK {
		t.Fatalf("login status = %d, want 200", loginResp.StatusCode)
	}

	// 4. Wrong password vs unknown email return identical 401 generic error
	postLogin := func(body string) (int, response.ErrorEnvelope) {
		r, err := http.Post(srv.URL+"/api/v1/auth/login", "application/json", bytes.NewBufferString(body))
		if err != nil {
			t.Fatalf("login request failed: %v", err)
		}
		defer r.Body.Close()
		var env response.ErrorEnvelope
		if err := json.NewDecoder(r.Body).Decode(&env); err != nil {
			t.Fatalf("decode error envelope failed: %v", err)
		}
		return r.StatusCode, env
	}

	codeWrong, envWrong := postLogin(`{"email":"` + email + `","password":"Wrong-Password-123!"}`)
	codeMissing, envMissing := postLogin(`{"email":"missing-` + uuid.NewString() + `@example.test","password":"Wrong-Password-123!"}`)

	if codeWrong != http.StatusUnauthorized || codeMissing != http.StatusUnauthorized {
		t.Fatalf("expected (401, 401), got (%d, %d)", codeWrong, codeMissing)
	}
	if envWrong.Error.Code != envMissing.Error.Code || envWrong.Error.Message != envMissing.Error.Message {
		t.Errorf("anti-enumeration mismatch: %+v vs %+v", envWrong, envMissing)
	}
}

type inMemoryAuthStore struct {
	users map[string]auth.AuthRecord
}

func (s *inMemoryAuthStore) CreateUser(_ context.Context, input auth.CreateUserInput) (auth.User, error) {
	email := auth.NormalizeEmail(input.Email)
	if _, exists := s.users[email]; exists {
		return auth.User{}, apperror.Conflict("email_already_exists", "An account with this email already exists.")
	}
	now := time.Now().UTC()
	u := auth.User{
		ID:        uuid.New(),
		Name:      input.Name,
		Email:     email,
		Timezone:  input.Timezone,
		CreatedAt: now,
		UpdatedAt: now,
	}
	s.users[email] = auth.AuthRecord{User: u, PasswordHash: input.PasswordHash}
	return u, nil
}

func (s *inMemoryAuthStore) GetUserByEmailForAuth(_ context.Context, email string) (auth.AuthRecord, error) {
	rec, ok := s.users[auth.NormalizeEmail(email)]
	if !ok {
		return auth.AuthRecord{}, apperror.NotFound("user_not_found", "User not found.")
	}
	return rec, nil
}

func (s *inMemoryAuthStore) UpdatePasswordHash(_ context.Context, userID uuid.UUID, passwordHash string) error {
	for email, rec := range s.users {
		if rec.User.ID == userID {
			rec.PasswordHash = passwordHash
			s.users[email] = rec
			return nil
		}
	}
	return apperror.NotFound("user_not_found", "User not found.")
}

func TestServer_AuthRoutesEndToEndInMemory(t *testing.T) {
	pwSvc, err := auth.NewPasswordService(auth.Argon2Params{
		MemoryKiB:   4096,
		Iterations:  2,
		Parallelism: 1,
		SaltLength:  16,
		KeyLength:   32,
	})
	if err != nil {
		t.Fatalf("NewPasswordService failed: %v", err)
	}
	store := &inMemoryAuthStore{users: make(map[string]auth.AuthRecord)}
	authSvc, err := auth.NewService(store, pwSvc, testLogger())
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}
	authHandler, err := handlers.NewAuthHandler(authSvc, testLogger())
	if err != nil {
		t.Fatalf("NewAuthHandler failed: %v", err)
	}

	srv := httptest.NewServer(Router(testConfig(), testLogger(), Dependencies{
		Readiness: stubReadinessChecker{},
		Auth:      authHandler,
	}))
	defer srv.Close()

	// Register
	regResp, err := http.Post(
		srv.URL+"/api/v1/auth/register",
		"application/json",
		strings.NewReader(`{"name":"Grace Hopper","email":"Grace@Orbit.Test","password":"Compiler-Pioneer-1952!"}`),
	)
	if err != nil {
		t.Fatalf("register request failed: %v", err)
	}
	regResp.Body.Close()
	if regResp.StatusCode != http.StatusCreated {
		t.Fatalf("register status = %d, want 201", regResp.StatusCode)
	}

	// Login success
	loginResp, err := http.Post(
		srv.URL+"/api/v1/auth/login",
		"application/json",
		strings.NewReader(`{"email":"grace@orbit.test","password":"Compiler-Pioneer-1952!"}`),
	)
	if err != nil {
		t.Fatalf("login request failed: %v", err)
	}
	loginResp.Body.Close()
	if loginResp.StatusCode != http.StatusOK {
		t.Fatalf("login status = %d, want 200", loginResp.StatusCode)
	}

	// Untrusted origin on login is blocked by C10 OriginValidation
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/auth/login", strings.NewReader(`{"email":"grace@orbit.test","password":"Compiler-Pioneer-1952!"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://evil.example")
	evilResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("evil origin request failed: %v", err)
	}
	evilResp.Body.Close()
	if evilResp.StatusCode != http.StatusForbidden {
		t.Fatalf("evil origin status = %d, want 403", evilResp.StatusCode)
	}
}
