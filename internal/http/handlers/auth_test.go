package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/BHMario/orbit/internal/apperror"
	"github.com/BHMario/orbit/internal/auth"
	"github.com/BHMario/orbit/internal/http/response"
)

type stubAuthService struct {
	registerFn func(ctx context.Context, input auth.RegisterInput) (auth.User, error)
	loginFn    func(ctx context.Context, input auth.LoginInput) (auth.User, error)
}

func (s *stubAuthService) Register(ctx context.Context, input auth.RegisterInput) (auth.User, error) {
	return s.registerFn(ctx, input)
}

func (s *stubAuthService) Login(ctx context.Context, input auth.LoginInput) (auth.User, error) {
	return s.loginFn(ctx, input)
}

func silentTestLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
}

func TestAuthHandler_Register(t *testing.T) {
	userID := uuid.New()
	now := time.Now().UTC()

	h, err := NewAuthHandler(&stubAuthService{
		registerFn: func(_ context.Context, input auth.RegisterInput) (auth.User, error) {
			if input.Email == "taken@orbit.test" {
				return auth.User{}, apperror.Conflict("email_already_exists", "An account with this email already exists.")
			}
			return auth.User{
				ID:        userID,
				Name:      input.Name,
				Email:     input.Email,
				Timezone:  input.Timezone,
				CreatedAt: now,
				UpdatedAt: now,
			}, nil
		},
	}, silentTestLogger())
	if err != nil {
		t.Fatalf("NewAuthHandler failed: %v", err)
	}

	t.Run("success returns 201 without credentials", func(t *testing.T) {
		body := `{"name":"Ada Lovelace","email":"Ada@Orbit.Test","password":"Strong-Password-1843!"}`
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", strings.NewReader(body))
		req = req.WithContext(response.WithRequestID(req.Context(), "req-1"))
		rec := httptest.NewRecorder()

		h.Register().ServeHTTP(rec, req)

		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d, want 201; body=%s", rec.Code, rec.Body.String())
		}

		raw := rec.Body.String()
		if strings.Contains(raw, "password_hash") || strings.Contains(raw, "Strong-Password-1843!") {
			t.Fatalf("response exposed credential material: %s", raw)
		}

		var res AuthResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
			t.Fatalf("failed to decode AuthResponse: %v", err)
		}
		if res.User.ID != userID || res.User.Email != "ada@orbit.test" || res.User.Timezone != "UTC" {
			t.Errorf("unexpected user response: %+v", res.User)
		}
	})

	t.Run("validation error returns 422 with fields", func(t *testing.T) {
		body := `{"name":"","email":"bad","password":"short"}`
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", strings.NewReader(body))
		req = req.WithContext(response.WithRequestID(req.Context(), "req-2"))
		rec := httptest.NewRecorder()

		h.Register().ServeHTTP(rec, req)

		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("status = %d, want 422", rec.Code)
		}

		var env response.ErrorEnvelope
		if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
			t.Fatalf("decode error envelope failed: %v", err)
		}
		if env.Error.Code != "validation_error" || env.Error.Fields["email"] == "" || env.Error.Fields["password"] == "" {
			t.Errorf("unexpected error envelope: %+v", env)
		}
	})

	t.Run("unknown field returns 400", func(t *testing.T) {
		body := `{"name":"Ada","email":"ada@orbit.test","password":"Strong-Password-1843!","role":"owner"}`
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", strings.NewReader(body))
		rec := httptest.NewRecorder()

		h.Register().ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", rec.Code)
		}
	})

	t.Run("duplicate email returns 409", func(t *testing.T) {
		body := `{"name":"Ada","email":"taken@orbit.test","password":"Strong-Password-1843!"}`
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", strings.NewReader(body))
		rec := httptest.NewRecorder()

		h.Register().ServeHTTP(rec, req)

		if rec.Code != http.StatusConflict {
			t.Fatalf("status = %d, want 409", rec.Code)
		}
	})
}

func TestAuthHandler_LoginGenericInvalidCredentials(t *testing.T) {
	userID := uuid.New()
	now := time.Now().UTC()

	h, err := NewAuthHandler(&stubAuthService{
		loginFn: func(_ context.Context, input auth.LoginInput) (auth.User, error) {
			if input.Email == "ada@orbit.test" && input.Password == "Correct-Password-1843!" {
				return auth.User{
					ID:        userID,
					Name:      "Ada",
					Email:     input.Email,
					Timezone:  "UTC",
					CreatedAt: now,
					UpdatedAt: now,
				}, nil
			}
			return auth.User{}, apperror.Unauthorized("invalid_credentials", "Invalid email or password.")
		},
	}, silentTestLogger())
	if err != nil {
		t.Fatalf("NewAuthHandler failed: %v", err)
	}

	t.Run("valid login returns 200", func(t *testing.T) {
		body := `{"email":"ADA@orbit.test","password":"Correct-Password-1843!"}`
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(body))
		rec := httptest.NewRecorder()

		h.Login().ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
		}
		var res AuthResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
			t.Fatalf("decode failed: %v", err)
		}
		if res.User.ID != userID {
			t.Errorf("got user %s, want %s", res.User.ID, userID)
		}
	})

	t.Run("wrong password and unknown account return identical payload", func(t *testing.T) {
		doLogin := func(payload string) (int, response.ErrorEnvelope) {
			req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBufferString(payload))
			req = req.WithContext(response.WithRequestID(req.Context(), "same-req-id"))
			rec := httptest.NewRecorder()
			h.Login().ServeHTTP(rec, req)

			var env response.ErrorEnvelope
			if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
				t.Fatalf("decode failed: %v", err)
			}
			return rec.Code, env
		}

		statusA, envA := doLogin(`{"email":"ada@orbit.test","password":"Wrong-Password-1!"}`)
		statusB, envB := doLogin(`{"email":"nonexistent@orbit.test","password":"Wrong-Password-1!"}`)

		if statusA != http.StatusUnauthorized || statusB != http.StatusUnauthorized {
			t.Fatalf("statuses = (%d, %d), want (401, 401)", statusA, statusB)
		}
		if envA.Error.Code != envB.Error.Code || envA.Error.Message != envB.Error.Message {
			t.Errorf("login errors differ: %+v vs %+v", envA, envB)
		}
	})
}
