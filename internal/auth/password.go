// Package auth defines user account models, email/password policies,
// Argon2id password hashing, and user persistence helpers.
package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"

	"github.com/BHMario/orbit/internal/apperror"
)

const (
	// DefaultArgon2MemoryKiB is 64 MiB per OWASP recommendations.
	DefaultArgon2MemoryKiB uint32 = 65536
	// DefaultArgon2Iterations is the time cost parameter.
	DefaultArgon2Iterations uint32 = 3
	// DefaultArgon2Parallelism is the thread count parameter.
	DefaultArgon2Parallelism uint8 = 2
	// DefaultArgon2SaltLength is 16 bytes (128 bits).
	DefaultArgon2SaltLength uint32 = 16
	// DefaultArgon2KeyLength is 32 bytes (256 bits).
	DefaultArgon2KeyLength uint32 = 32

	// MaxArgon2MemoryKiB caps parsed PHC memory to prevent DoS from malformed hashes.
	maxArgon2MemoryKiB uint32 = 1 << 20 // 1 GiB
	maxArgon2Time      uint32 = 32
)

// Argon2Params configures Argon2id key derivation.
type Argon2Params struct {
	MemoryKiB   uint32
	Iterations  uint32
	Parallelism uint8
	SaltLength  uint32
	KeyLength   uint32
}

// DefaultArgon2Params returns the documented baseline Argon2id parameters.
func DefaultArgon2Params() Argon2Params {
	return Argon2Params{
		MemoryKiB:   DefaultArgon2MemoryKiB,
		Iterations:  DefaultArgon2Iterations,
		Parallelism: DefaultArgon2Parallelism,
		SaltLength:  DefaultArgon2SaltLength,
		KeyLength:   DefaultArgon2KeyLength,
	}
}

// PasswordService hashes and verifies passwords using Argon2id.
type PasswordService struct {
	params Argon2Params
}

// NewPasswordService creates a PasswordService after validating Argon2id parameters.
func NewPasswordService(params Argon2Params) (*PasswordService, error) {
	if params.SaltLength == 0 {
		params.SaltLength = DefaultArgon2SaltLength
	}
	if params.KeyLength == 0 {
		params.KeyLength = DefaultArgon2KeyLength
	}
	if params.MemoryKiB < 1024 || params.MemoryKiB > maxArgon2MemoryKiB {
		return nil, fmt.Errorf("argon2 memory KiB must be between 1024 and %d", maxArgon2MemoryKiB)
	}
	if params.Iterations < 1 || params.Iterations > maxArgon2Time {
		return nil, fmt.Errorf("argon2 iterations must be between 1 and %d", maxArgon2Time)
	}
	if params.Parallelism < 1 {
		return nil, errors.New("argon2 parallelism must be >= 1")
	}
	if params.SaltLength < 16 {
		return nil, errors.New("argon2 salt length must be >= 16 bytes")
	}
	if params.KeyLength < 16 {
		return nil, errors.New("argon2 key length must be >= 16 bytes")
	}

	return &PasswordService{params: params}, nil
}

// Hash generates a non-deterministic Argon2id PHC hash string using a fresh random salt.
// Errors never expose the plaintext password.
func (s *PasswordService) Hash(password string) (string, error) {
	if err := ValidatePassword(password, ""); err != nil {
		return "", err
	}

	salt := make([]byte, s.params.SaltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", apperror.Internal(fmt.Errorf("generate password salt: %w", err))
	}

	hash := argon2.IDKey(
		[]byte(password),
		salt,
		s.params.Iterations,
		s.params.MemoryKiB,
		s.params.Parallelism,
		s.params.KeyLength,
	)

	encodedSalt := base64.RawStdEncoding.EncodeToString(salt)
	encodedHash := base64.RawStdEncoding.EncodeToString(hash)

	return fmt.Sprintf(
		"$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version,
		s.params.MemoryKiB,
		s.params.Iterations,
		s.params.Parallelism,
		encodedSalt,
		encodedHash,
	), nil
}

// Verify compares a plaintext password against an Argon2id PHC encoded hash in constant time.
// Returns (false, nil) when the password does not match; returns an error only if the stored
// hash string is malformed or unsupported, without exposing either the password or hash.
func (s *PasswordService) Verify(password, encodedHash string) (bool, error) {
	if password == "" || len(password) > MaxPasswordLength {
		return false, nil
	}

	params, salt, expectedHash, err := decodeArgon2Hash(encodedHash)
	if err != nil {
		return false, err
	}

	candidate := argon2.IDKey(
		[]byte(password),
		salt,
		params.Iterations,
		params.MemoryKiB,
		params.Parallelism,
		params.KeyLength,
	)

	if subtle.ConstantTimeCompare(candidate, expectedHash) == 1 {
		return true, nil
	}
	return false, nil
}

// NeedsRehash reports whether encodedHash uses parameters weaker or different from s.params.
func (s *PasswordService) NeedsRehash(encodedHash string) bool {
	params, _, _, err := decodeArgon2Hash(encodedHash)
	if err != nil {
		return true
	}
	return params.MemoryKiB != s.params.MemoryKiB ||
		params.Iterations != s.params.Iterations ||
		params.Parallelism != s.params.Parallelism ||
		params.KeyLength != s.params.KeyLength
}

// IsArgon2Hash reports whether s appears to be a well-formed Argon2id PHC string.
func IsArgon2Hash(encoded string) bool {
	_, _, _, err := decodeArgon2Hash(encoded)
	return err == nil
}

func decodeArgon2Hash(encoded string) (Argon2Params, []byte, []byte, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return Argon2Params{}, nil, nil, errors.New("invalid password hash format")
	}

	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return Argon2Params{}, nil, nil, errors.New("unsupported password hash version")
	}

	var mem uint32
	var iter uint32
	var par uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &mem, &iter, &par); err != nil {
		return Argon2Params{}, nil, nil, errors.New("invalid password hash parameters")
	}
	if mem < 1024 || mem > maxArgon2MemoryKiB || iter < 1 || iter > maxArgon2Time || par < 1 {
		return Argon2Params{}, nil, nil, errors.New("password hash parameters out of bounds")
	}

	salt, err := base64.RawStdEncoding.Strict().DecodeString(parts[4])
	if err != nil || len(salt) < 8 {
		return Argon2Params{}, nil, nil, errors.New("invalid password hash salt")
	}

	hash, err := base64.RawStdEncoding.Strict().DecodeString(parts[5])
	if err != nil || len(hash) < 16 || len(hash) > 128 {
		return Argon2Params{}, nil, nil, errors.New("invalid password hash digest")
	}

	return Argon2Params{
		MemoryKiB:   mem,
		Iterations:  iter,
		Parallelism: par,
		SaltLength:  uint32(len(salt)),
		KeyLength:   uint32(len(hash)),
	}, salt, hash, nil
}
