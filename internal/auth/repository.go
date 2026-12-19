package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/BHMario/orbit/internal/apperror"
	"github.com/BHMario/orbit/internal/persistence/sqlcdb"
)

const pgUniqueViolationCode = "23505"

// CreateUserInput contains the validated fields required to persist a new user.
// PasswordHash must already be an Argon2id PHC hash, never plaintext.
type CreateUserInput struct {
	Name         string
	Email        string
	PasswordHash string
	Timezone     string
}

// Repository handles user account persistence via sqlc queries.
type Repository struct {
	queries sqlcdb.Querier
}

// NewRepository constructs a user Repository backed by queries.
func NewRepository(queries sqlcdb.Querier) (*Repository, error) {
	if queries == nil {
		return nil, errors.New("sqlc queries instance is required")
	}
	return &Repository{queries: queries}, nil
}

// CreateUser inserts a new active user after verifying that PasswordHash is a valid
// Argon2id hash (defense in depth against accidentally persisting plaintext passwords).
func (r *Repository) CreateUser(ctx context.Context, input CreateUserInput) (User, error) {
	if !IsArgon2Hash(input.PasswordHash) {
		return User{}, apperror.Internal(errors.New("refusing to persist non-argon2id password hash"))
	}

	tz := input.Timezone
	if tz == "" {
		tz = DefaultTimezone
	}

	row, err := r.queries.CreateUser(ctx, sqlcdb.CreateUserParams{
		Name:         input.Name,
		Email:        NormalizeEmail(input.Email),
		PasswordHash: input.PasswordHash,
		Timezone:     tz,
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolationCode {
			return User{}, apperror.Conflict("email_already_exists", "An account with this email already exists.")
		}
		return User{}, apperror.Internal(fmt.Errorf("create user: %w", err))
	}

	return User{
		ID:              row.ID,
		Name:            row.Name,
		Email:           row.Email,
		EmailVerifiedAt: timestamptzPtr(row.EmailVerifiedAt),
		AvatarURL:       row.AvatarUrl,
		Timezone:        row.Timezone,
		CreatedAt:       row.CreatedAt,
		UpdatedAt:       row.UpdatedAt,
	}, nil
}

// GetUserByID fetches an active user without credentials.
func (r *Repository) GetUserByID(ctx context.Context, id uuid.UUID) (User, error) {
	row, err := r.queries.GetUserByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return User{}, apperror.NotFound("user_not_found", "User not found.")
		}
		return User{}, apperror.Internal(fmt.Errorf("get user by id: %w", err))
	}

	return User{
		ID:              row.ID,
		Name:            row.Name,
		Email:           row.Email,
		EmailVerifiedAt: timestamptzPtr(row.EmailVerifiedAt),
		AvatarURL:       row.AvatarUrl,
		Timezone:        row.Timezone,
		CreatedAt:       row.CreatedAt,
		UpdatedAt:       row.UpdatedAt,
	}, nil
}

// GetUserByEmailForAuth fetches an active user with their stored password hash for login checks.
func (r *Repository) GetUserByEmailForAuth(ctx context.Context, email string) (AuthRecord, error) {
	row, err := r.queries.GetUserByEmailForAuth(ctx, NormalizeEmail(email))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AuthRecord{}, apperror.NotFound("user_not_found", "User not found.")
		}
		return AuthRecord{}, apperror.Internal(fmt.Errorf("get user by email for auth: %w", err))
	}

	return AuthRecord{
		User: User{
			ID:              row.ID,
			Name:            row.Name,
			Email:           row.Email,
			EmailVerifiedAt: timestamptzPtr(row.EmailVerifiedAt),
			AvatarURL:       row.AvatarUrl,
			Timezone:        row.Timezone,
			CreatedAt:       row.CreatedAt,
			UpdatedAt:       row.UpdatedAt,
		},
		PasswordHash: row.PasswordHash,
	}, nil
}

// UserExistsByEmail reports whether an active user with email exists (case-insensitive).
func (r *Repository) UserExistsByEmail(ctx context.Context, email string) (bool, error) {
	exists, err := r.queries.UserExistsByEmail(ctx, NormalizeEmail(email))
	if err != nil {
		return false, apperror.Internal(fmt.Errorf("check user exists by email: %w", err))
	}
	return exists, nil
}

// UpdatePasswordHash replaces the user's password hash with a verified Argon2id PHC hash.
func (r *Repository) UpdatePasswordHash(ctx context.Context, userID uuid.UUID, passwordHash string) error {
	if !IsArgon2Hash(passwordHash) {
		return apperror.Internal(errors.New("refusing to persist non-argon2id password hash"))
	}

	rows, err := r.queries.UpdateUserPasswordHash(ctx, sqlcdb.UpdateUserPasswordHashParams{
		ID:           userID,
		PasswordHash: passwordHash,
	})
	if err != nil {
		return apperror.Internal(fmt.Errorf("update user password hash: %w", err))
	}
	if rows == 0 {
		return apperror.NotFound("user_not_found", "User not found.")
	}
	return nil
}

func timestamptzPtr(ts pgtype.Timestamptz) *time.Time {
	if !ts.Valid {
		return nil
	}
	t := ts.Time
	return &t
}
