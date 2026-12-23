package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/google/uuid"

	"github.com/BHMario/orbit/internal/apperror"
)

// UserStore defines the persistence operations required by the auth service.
type UserStore interface {
	CreateUser(ctx context.Context, input CreateUserInput) (User, error)
	GetUserByEmailForAuth(ctx context.Context, email string) (AuthRecord, error)
	UpdatePasswordHash(ctx context.Context, userID uuid.UUID, passwordHash string) error
}

// PasswordHasher hashes and verifies passwords.
type PasswordHasher interface {
	Hash(password string) (string, error)
	Verify(password, encodedHash string) (bool, error)
	NeedsRehash(encodedHash string) bool
}

// RegisterInput represents validated registration attributes.
type RegisterInput struct {
	Name     string
	Email    string
	Password string
	Timezone string
}

// LoginInput represents credentials submitted for login.
type LoginInput struct {
	Email    string
	Password string
}

// Service implements account registration and credential authentication.
type Service struct {
	store     UserStore
	passwords PasswordHasher
	logger    *slog.Logger
	dummyHash string
}

// NewService creates an auth Service and precomputes a dummy Argon2id hash so
// unknown-email login attempts perform constant-work verification.
func NewService(store UserStore, passwords PasswordHasher, logger *slog.Logger) (*Service, error) {
	if store == nil {
		return nil, errors.New("user store is required")
	}
	if passwords == nil {
		return nil, errors.New("password hasher is required")
	}
	if logger == nil {
		logger = slog.Default()
	}

	dummyHash, err := passwords.Hash("Orbit-Dummy-Timing-Guard-2026!")
	if err != nil {
		return nil, fmt.Errorf("initialize timing guard hash: %w", err)
	}

	return &Service{
		store:     store,
		passwords: passwords,
		logger:    logger,
		dummyHash: dummyHash,
	}, nil
}

// Register validates registration input, hashes the password with Argon2id, and creates the user.
func (s *Service) Register(ctx context.Context, input RegisterInput) (User, error) {
	cleanName, cleanEmail, cleanTZ, err := ValidateRegistrationInput(
		input.Name,
		input.Email,
		input.Password,
		input.Timezone,
	)
	if err != nil {
		return User{}, err
	}

	hash, err := s.passwords.Hash(input.Password)
	if err != nil {
		return User{}, err
	}

	user, err := s.store.CreateUser(ctx, CreateUserInput{
		Name:         cleanName,
		Email:        cleanEmail,
		PasswordHash: hash,
		Timezone:     cleanTZ,
	})
	if err != nil {
		var appErr *apperror.Error
		if errors.As(err, &appErr) && appErr.Kind == apperror.KindConflict {
			s.logger.Info("auth.register.conflict")
		}
		return User{}, err
	}

	s.logger.Info("auth.register.succeeded", "user_id", user.ID.String())
	return user, nil
}

// Login authenticates an account with email and password without revealing whether
// the email address is registered.
func (s *Service) Login(ctx context.Context, input LoginInput) (User, error) {
	cleanEmail, err := ValidateEmail(input.Email)
	if err != nil || input.Password == "" || len(input.Password) > MaxPasswordLength {
		// Perform dummy verification to keep timing consistent even on malformed/empty attempts.
		_, _ = s.passwords.Verify("Orbit-Invalid-Attempt-Guard", s.dummyHash)
		s.logger.Info("auth.login.failed", "reason", "invalid_credentials")
		return User{}, apperror.Unauthorized("invalid_credentials", "Invalid email or password.")
	}

	authRec, err := s.store.GetUserByEmailForAuth(ctx, cleanEmail)
	if err != nil {
		var appErr *apperror.Error
		if errors.As(err, &appErr) && appErr.Kind == apperror.KindNotFound {
			// Run Argon2id verification against dummyHash so nonexistent accounts
			// take comparable CPU time to wrong-password attempts.
			_, _ = s.passwords.Verify(input.Password, s.dummyHash)
			s.logger.Info("auth.login.failed", "reason", "invalid_credentials")
			return User{}, apperror.Unauthorized("invalid_credentials", "Invalid email or password.")
		}
		return User{}, err
	}

	matched, err := s.passwords.Verify(input.Password, authRec.PasswordHash)
	if err != nil {
		return User{}, apperror.Internal(fmt.Errorf("verify password for user %s: %w", authRec.User.ID, err))
	}
	if !matched {
		s.logger.Info("auth.login.failed", "reason", "invalid_credentials")
		return User{}, apperror.Unauthorized("invalid_credentials", "Invalid email or password.")
	}

	if s.passwords.NeedsRehash(authRec.PasswordHash) {
		if newHash, err := s.passwords.Hash(input.Password); err == nil {
			if updateErr := s.store.UpdatePasswordHash(ctx, authRec.User.ID, newHash); updateErr != nil {
				s.logger.Warn("failed to upgrade password hash", "user_id", authRec.User.ID.String(), "error", updateErr)
			}
		}
	}

	s.logger.Info("auth.login.succeeded", "user_id", authRec.User.ID.String())
	return authRec.User, nil
}
