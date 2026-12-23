package auth

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/BHMario/orbit/internal/apperror"
)

type memoryUserStore struct {
	usersByEmail map[string]AuthRecord
	updateCalls  int
	createErr    error
}

func newMemoryUserStore() *memoryUserStore {
	return &memoryUserStore{
		usersByEmail: make(map[string]AuthRecord),
	}
}

func (m *memoryUserStore) CreateUser(_ context.Context, input CreateUserInput) (User, error) {
	if m.createErr != nil {
		return User{}, m.createErr
	}
	email := NormalizeEmail(input.Email)
	if _, exists := m.usersByEmail[email]; exists {
		return User{}, apperror.Conflict("email_already_exists", "An account with this email already exists.")
	}
	now := time.Now().UTC()
	u := User{
		ID:        uuid.New(),
		Name:      input.Name,
		Email:     email,
		Timezone:  input.Timezone,
		CreatedAt: now,
		UpdatedAt: now,
	}
	m.usersByEmail[email] = AuthRecord{User: u, PasswordHash: input.PasswordHash}
	return u, nil
}

func (m *memoryUserStore) GetUserByEmailForAuth(_ context.Context, email string) (AuthRecord, error) {
	rec, exists := m.usersByEmail[NormalizeEmail(email)]
	if !exists {
		return AuthRecord{}, apperror.NotFound("user_not_found", "User not found.")
	}
	return rec, nil
}

func (m *memoryUserStore) UpdatePasswordHash(_ context.Context, userID uuid.UUID, passwordHash string) error {
	m.updateCalls++
	for email, rec := range m.usersByEmail {
		if rec.User.ID == userID {
			rec.PasswordHash = passwordHash
			m.usersByEmail[email] = rec
			return nil
		}
	}
	return apperror.NotFound("user_not_found", "User not found.")
}

type spyHasher struct {
	inner       PasswordHasher
	verifyCalls int
}

func (s *spyHasher) Hash(password string) (string, error) {
	return s.inner.Hash(password)
}

func (s *spyHasher) Verify(password, encodedHash string) (bool, error) {
	s.verifyCalls++
	return s.inner.Verify(password, encodedHash)
}

func (s *spyHasher) NeedsRehash(encodedHash string) bool {
	return s.inner.NeedsRehash(encodedHash)
}

func silentLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
}

func TestService_RegisterAndLogin(t *testing.T) {
	pwSvc, err := NewPasswordService(testArgon2Params())
	if err != nil {
		t.Fatalf("NewPasswordService failed: %v", err)
	}
	spy := &spyHasher{inner: pwSvc}
	store := newMemoryUserStore()

	svc, err := NewService(store, spy, silentLogger())
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}

	user, err := svc.Register(context.Background(), RegisterInput{
		Name:     "  Grace Hopper ",
		Email:    "Grace@Orbit.Test",
		Password: "Compiler-Pioneer-1952!",
		Timezone: "UTC",
	})
	if err != nil {
		t.Fatalf("Register failed: %v", err)
	}
	if user.Email != "grace@orbit.test" || user.Name != "Grace Hopper" {
		t.Errorf("unexpected user: %+v", user)
	}

	// Duplicate registration fails with Conflict.
	_, err = svc.Register(context.Background(), RegisterInput{
		Name:     "Grace Duplicate",
		Email:    "grace@orbit.test",
		Password: "Another-Strong-Password-99!",
	})
	var appErr *apperror.Error
	if !errors.As(err, &appErr) || appErr.Kind != apperror.KindConflict {
		t.Fatalf("expected KindConflict, got %v", err)
	}

	// Valid login succeeds (case-insensitive email).
	loggedIn, err := svc.Login(context.Background(), LoginInput{
		Email:    "  GRACE@orbit.test ",
		Password: "Compiler-Pioneer-1952!",
	})
	if err != nil {
		t.Fatalf("Login failed: %v", err)
	}
	if loggedIn.ID != user.ID {
		t.Errorf("loggedIn.ID = %s, want %s", loggedIn.ID, user.ID)
	}

	// Wrong password and unknown email produce identical generic errors AND both run Verify.
	beforeWrong := spy.verifyCalls
	_, errWrongPass := svc.Login(context.Background(), LoginInput{
		Email:    "grace@orbit.test",
		Password: "Wrong-Password-Attempt-1!",
	})
	wrongCalls := spy.verifyCalls - beforeWrong

	beforeUnknown := spy.verifyCalls
	_, errUnknownEmail := svc.Login(context.Background(), LoginInput{
		Email:    "nobody@orbit.test",
		Password: "Wrong-Password-Attempt-1!",
	})
	unknownCalls := spy.verifyCalls - beforeUnknown

	if wrongCalls != 1 || unknownCalls != 1 {
		t.Errorf("expected constant-work verify calls (1, 1), got (%d, %d)", wrongCalls, unknownCalls)
	}

	var errA, errB *apperror.Error
	if !errors.As(errWrongPass, &errA) || !errors.As(errUnknownEmail, &errB) {
		t.Fatalf("expected *apperror.Error for both failures, got (%v, %v)", errWrongPass, errUnknownEmail)
	}
	if errA.Kind != apperror.KindUnauthorized || errB.Kind != apperror.KindUnauthorized ||
		errA.Code != errB.Code || errA.Message != errB.Message {
		t.Errorf("login errors differ and could reveal account existence: %+v vs %+v", errA, errB)
	}
}

func TestService_LoginUpgradesWeakHashWhenNeeded(t *testing.T) {
	weakSvc, _ := NewPasswordService(testArgon2Params())
	strongSvc, _ := NewPasswordService(Argon2Params{
		MemoryKiB:   8192,
		Iterations:  2,
		Parallelism: 1,
		SaltLength:  16,
		KeyLength:   32,
	})

	store := newMemoryUserStore()
	weakHash, _ := weakSvc.Hash("Upgrade-My-Hash-2026!")
	_, _ = store.CreateUser(context.Background(), CreateUserInput{
		Name:         "Ada",
		Email:        "ada@orbit.test",
		PasswordHash: weakHash,
		Timezone:     "UTC",
	})

	svc, _ := NewService(store, strongSvc, silentLogger())
	if _, err := svc.Login(context.Background(), LoginInput{
		Email:    "ada@orbit.test",
		Password: "Upgrade-My-Hash-2026!",
	}); err != nil {
		t.Fatalf("Login failed: %v", err)
	}

	if store.updateCalls != 1 {
		t.Errorf("expected 1 rehash update, got %d", store.updateCalls)
	}
	if store.usersByEmail["ada@orbit.test"].PasswordHash == weakHash {
		t.Error("expected stored password hash to be upgraded")
	}
}
