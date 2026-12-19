package auth

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/BHMario/orbit/db/migrations"
	"github.com/BHMario/orbit/internal/apperror"
	"github.com/BHMario/orbit/internal/persistence"
	"github.com/BHMario/orbit/internal/persistence/sqlcdb"
)

type stubQuerier struct {
	createUserFn             func(ctx context.Context, arg sqlcdb.CreateUserParams) (sqlcdb.CreateUserRow, error)
	getUserByEmailForAuthFn  func(ctx context.Context, email string) (sqlcdb.GetUserByEmailForAuthRow, error)
	getUserByIDFn            func(ctx context.Context, id uuid.UUID) (sqlcdb.GetUserByIDRow, error)
	updateUserPasswordHashFn func(ctx context.Context, arg sqlcdb.UpdateUserPasswordHashParams) (int64, error)
	userExistsByEmailFn      func(ctx context.Context, email string) (bool, error)
}

func (s *stubQuerier) CheckDatabaseReadiness(_ context.Context) (int32, error) { return 1, nil }
func (s *stubQuerier) CreateUser(ctx context.Context, arg sqlcdb.CreateUserParams) (sqlcdb.CreateUserRow, error) {
	return s.createUserFn(ctx, arg)
}
func (s *stubQuerier) GetUserByEmailForAuth(ctx context.Context, email string) (sqlcdb.GetUserByEmailForAuthRow, error) {
	return s.getUserByEmailForAuthFn(ctx, email)
}
func (s *stubQuerier) GetUserByID(ctx context.Context, id uuid.UUID) (sqlcdb.GetUserByIDRow, error) {
	return s.getUserByIDFn(ctx, id)
}
func (s *stubQuerier) UpdateUserPasswordHash(ctx context.Context, arg sqlcdb.UpdateUserPasswordHashParams) (int64, error) {
	return s.updateUserPasswordHashFn(ctx, arg)
}
func (s *stubQuerier) UserExistsByEmail(ctx context.Context, email string) (bool, error) {
	return s.userExistsByEmailFn(ctx, email)
}

func TestRepository_RefusesPlaintextPasswordHash(t *testing.T) {
	called := false
	repo, err := NewRepository(&stubQuerier{
		createUserFn: func(_ context.Context, _ sqlcdb.CreateUserParams) (sqlcdb.CreateUserRow, error) {
			called = true
			return sqlcdb.CreateUserRow{}, nil
		},
		updateUserPasswordHashFn: func(_ context.Context, _ sqlcdb.UpdateUserPasswordHashParams) (int64, error) {
			called = true
			return 1, nil
		},
	})
	if err != nil {
		t.Fatalf("NewRepository failed: %v", err)
	}

	_, err = repo.CreateUser(context.Background(), CreateUserInput{
		Name:         "Ada",
		Email:        "ada@example.com",
		PasswordHash: "plaintext-password",
	})
	if err == nil {
		t.Fatal("expected error when passing plaintext password to CreateUser")
	}
	if called {
		t.Fatal("CreateUser query should not be executed for non-argon2id hash")
	}

	err = repo.UpdatePasswordHash(context.Background(), uuid.New(), "plaintext-password")
	if err == nil {
		t.Fatal("expected error when passing plaintext password to UpdatePasswordHash")
	}
	if called {
		t.Fatal("UpdateUserPasswordHash query should not be executed for non-argon2id hash")
	}
}

func TestRepository_MapsDBErrors(t *testing.T) {
	pwSvc, _ := NewPasswordService(testArgon2Params())
	validHash, _ := pwSvc.Hash("Valid-Pass-1234")

	repo, _ := NewRepository(&stubQuerier{
		createUserFn: func(_ context.Context, arg sqlcdb.CreateUserParams) (sqlcdb.CreateUserRow, error) {
			if arg.Email != "ada@example.com" {
				t.Errorf("expected normalized email, got %q", arg.Email)
			}
			return sqlcdb.CreateUserRow{}, &pgconn.PgError{Code: pgUniqueViolationCode}
		},
		getUserByIDFn: func(_ context.Context, _ uuid.UUID) (sqlcdb.GetUserByIDRow, error) {
			return sqlcdb.GetUserByIDRow{}, pgx.ErrNoRows
		},
		getUserByEmailForAuthFn: func(_ context.Context, _ string) (sqlcdb.GetUserByEmailForAuthRow, error) {
			return sqlcdb.GetUserByEmailForAuthRow{}, pgx.ErrNoRows
		},
	})

	_, err := repo.CreateUser(context.Background(), CreateUserInput{
		Name:         "Ada",
		Email:        "  ADA@Example.COM ",
		PasswordHash: validHash,
	})
	var appErr *apperror.Error
	if !errors.As(err, &appErr) || appErr.Kind != apperror.KindConflict {
		t.Fatalf("expected KindConflict, got %v", err)
	}

	_, err = repo.GetUserByID(context.Background(), uuid.New())
	if !errors.As(err, &appErr) || appErr.Kind != apperror.KindNotFound {
		t.Fatalf("expected KindNotFound, got %v", err)
	}

	_, err = repo.GetUserByEmailForAuth(context.Background(), "ada@example.com")
	if !errors.As(err, &appErr) || appErr.Kind != apperror.KindNotFound {
		t.Fatalf("expected KindNotFound, got %v", err)
	}
}

func TestRepository_IntegrationPostgreSQL(t *testing.T) {
	testURL := os.Getenv("DATABASE_TEST_URL")
	if testURL == "" {
		t.Skip("DATABASE_TEST_URL not set; skipping PostgreSQL user repository test")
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

	pwSvc, err := NewPasswordService(testArgon2Params())
	if err != nil {
		t.Fatalf("NewPasswordService failed: %v", err)
	}

	rawPassword := "Orbit-Secret-Pass-2026!"
	hash, err := pwSvc.Hash(rawPassword)
	if err != nil {
		t.Fatalf("Hash failed: %v", err)
	}

	repo, err := NewRepository(sqlcdb.New(pool))
	if err != nil {
		t.Fatalf("NewRepository failed: %v", err)
	}

	email := "c11-" + uuid.NewString() + "@example.test"
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM users WHERE email = $1", email)
	})

	created, err := repo.CreateUser(ctx, CreateUserInput{
		Name:         "Ada Lovelace",
		Email:        email,
		PasswordHash: hash,
		Timezone:     "UTC",
	})
	if err != nil {
		t.Fatalf("CreateUser failed: %v", err)
	}

	// Verify case-insensitive CITEXT lookup.
	exists, err := repo.UserExistsByEmail(ctx, "  "+email+" ")
	if err != nil || !exists {
		t.Fatalf("UserExistsByEmail = (%v, %v), want (true, nil)", exists, err)
	}

	authRec, err := repo.GetUserByEmailForAuth(ctx, email)
	if err != nil {
		t.Fatalf("GetUserByEmailForAuth failed: %v", err)
	}
	if authRec.PasswordHash == rawPassword {
		t.Fatal("plaintext password was persisted in database")
	}
	if ok, err := pwSvc.Verify(rawPassword, authRec.PasswordHash); err != nil || !ok {
		t.Fatalf("stored hash verification failed: (%v, %v)", ok, err)
	}

	fetched, err := repo.GetUserByID(ctx, created.ID)
	if err != nil || fetched.ID != created.ID {
		t.Fatalf("GetUserByID failed: (%+v, %v)", fetched, err)
	}

	// Duplicate email should fail with Conflict.
	_, err = repo.CreateUser(ctx, CreateUserInput{
		Name:         "Duplicate",
		Email:        email,
		PasswordHash: hash,
	})
	var appErr *apperror.Error
	if !errors.As(err, &appErr) || appErr.Kind != apperror.KindConflict {
		t.Fatalf("expected KindConflict for duplicate email, got %v", err)
	}

	// Update password hash.
	newHash, err := pwSvc.Hash("Another-Strong-Pass-99!")
	if err != nil {
		t.Fatalf("Hash 2 failed: %v", err)
	}
	if err := repo.UpdatePasswordHash(ctx, created.ID, newHash); err != nil {
		t.Fatalf("UpdatePasswordHash failed: %v", err)
	}
}
