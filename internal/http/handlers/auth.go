package handlers

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/BHMario/orbit/internal/auth"
	"github.com/BHMario/orbit/internal/http/request"
	"github.com/BHMario/orbit/internal/http/response"
	"github.com/BHMario/orbit/internal/validation"
)

// AuthService defines the application operations used by auth HTTP handlers.
type AuthService interface {
	Register(ctx context.Context, input auth.RegisterInput) (auth.User, error)
	Login(ctx context.Context, input auth.LoginInput) (auth.User, error)
}

// RegisterRequest is the JSON payload for POST /api/v1/auth/register.
type RegisterRequest struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
	Timezone string `json:"timezone"`
}

// Validate checks registration fields using Orbit's shared policies.
func (r *RegisterRequest) Validate() error {
	cleanName, cleanEmail, cleanTZ, err := auth.ValidateRegistrationInput(
		r.Name,
		r.Email,
		r.Password,
		r.Timezone,
	)
	if err != nil {
		return err
	}
	r.Name = cleanName
	r.Email = cleanEmail
	r.Timezone = cleanTZ
	return nil
}

// LoginRequest is the JSON payload for POST /api/v1/auth/login.
type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// Validate performs base field validation for login without revealing account rules or existence.
func (r *LoginRequest) Validate() error {
	v := validation.New()
	r.Email = v.Email("email", r.Email)
	if r.Password == "" {
		v.AddError("password", "Password is required.")
	} else if len(r.Password) > auth.MaxPasswordLength {
		v.AddError("password", "Password exceeds maximum length.")
	}
	return v.Err()
}

// UserResponse is the safe JSON representation of a user account (never includes password_hash).
type UserResponse struct {
	ID              uuid.UUID  `json:"id"`
	Name            string     `json:"name"`
	Email           string     `json:"email"`
	EmailVerifiedAt *time.Time `json:"email_verified_at"`
	AvatarURL       *string    `json:"avatar_url"`
	Timezone        string     `json:"timezone"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

// AuthResponse wraps an authenticated or newly registered user.
type AuthResponse struct {
	User UserResponse `json:"user"`
}

// AuthHandler serves authentication endpoints.
type AuthHandler struct {
	service AuthService
	logger  *slog.Logger
}

// NewAuthHandler creates an AuthHandler backed by service.
func NewAuthHandler(service AuthService, logger *slog.Logger) (*AuthHandler, error) {
	if service == nil {
		return nil, errors.New("auth service is required")
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &AuthHandler{
		service: service,
		logger:  logger,
	}, nil
}

// Register handles POST /api/v1/auth/register.
func (h *AuthHandler) Register() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req RegisterRequest
		if err := request.DecodeAndValidate(w, r, &req, request.DefaultMaxBodyBytes); err != nil {
			response.WriteError(w, r, h.logger, err)
			return
		}

		user, err := h.service.Register(r.Context(), auth.RegisterInput{
			Name:     req.Name,
			Email:    req.Email,
			Password: req.Password,
			Timezone: req.Timezone,
		})
		if err != nil {
			response.WriteError(w, r, h.logger, err)
			return
		}

		response.JSON(w, http.StatusCreated, AuthResponse{
			User: toUserResponse(user),
		})
	}
}

// Login handles POST /api/v1/auth/login.
func (h *AuthHandler) Login() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req LoginRequest
		if err := request.DecodeAndValidate(w, r, &req, request.DefaultMaxBodyBytes); err != nil {
			response.WriteError(w, r, h.logger, err)
			return
		}

		user, err := h.service.Login(r.Context(), auth.LoginInput{
			Email:    req.Email,
			Password: req.Password,
		})
		if err != nil {
			response.WriteError(w, r, h.logger, err)
			return
		}

		response.JSON(w, http.StatusOK, AuthResponse{
			User: toUserResponse(user),
		})
	}
}

func toUserResponse(u auth.User) UserResponse {
	return UserResponse{
		ID:              u.ID,
		Name:            u.Name,
		Email:           u.Email,
		EmailVerifiedAt: u.EmailVerifiedAt,
		AvatarURL:       u.AvatarURL,
		Timezone:        u.Timezone,
		CreatedAt:       u.CreatedAt,
		UpdatedAt:       u.UpdatedAt,
	}
}
