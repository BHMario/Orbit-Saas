package auth

import (
	"strings"
	"testing"
)

func testArgon2Params() Argon2Params {
	// Keep fast in unit tests while staying within valid parameter bounds.
	return Argon2Params{
		MemoryKiB:   4096,
		Iterations:  2,
		Parallelism: 1,
		SaltLength:  16,
		KeyLength:   32,
	}
}

func TestPasswordService_HashIsNonDeterministicAndVerifies(t *testing.T) {
	svc, err := NewPasswordService(testArgon2Params())
	if err != nil {
		t.Fatalf("NewPasswordService failed: %v", err)
	}

	secret := "Correct-Horse-Battery-99!"
	h1, err := svc.Hash(secret)
	if err != nil {
		t.Fatalf("first Hash failed: %v", err)
	}
	h2, err := svc.Hash(secret)
	if err != nil {
		t.Fatalf("second Hash failed: %v", err)
	}

	if h1 == h2 {
		t.Fatal("expected non-deterministic hashes with unique salts, got identical hashes")
	}
	if strings.Contains(h1, secret) {
		t.Fatal("hash output must never contain plaintext password")
	}
	if !strings.HasPrefix(h1, "$argon2id$v=19$m=4096,t=2,p=1$") {
		t.Errorf("unexpected PHC hash prefix: %q", h1)
	}
	if !IsArgon2Hash(h1) {
		t.Error("IsArgon2Hash returned false for valid hash")
	}

	ok, err := svc.Verify(secret, h1)
	if err != nil || !ok {
		t.Fatalf("Verify(correct) = (%v, %v), want (true, nil)", ok, err)
	}
	ok, err = svc.Verify(secret, h2)
	if err != nil || !ok {
		t.Fatalf("Verify(correct, h2) = (%v, %v), want (true, nil)", ok, err)
	}

	ok, err = svc.Verify("Wrong-Password-123!", h1)
	if err != nil || ok {
		t.Fatalf("Verify(wrong) = (%v, %v), want (false, nil)", ok, err)
	}

	ok, err = svc.Verify("", h1)
	if err != nil || ok {
		t.Fatalf("Verify(empty) = (%v, %v), want (false, nil)", ok, err)
	}
}

func TestPasswordService_RejectsInvalidInputsWithoutLeakingSecrets(t *testing.T) {
	svc, err := NewPasswordService(testArgon2Params())
	if err != nil {
		t.Fatalf("NewPasswordService failed: %v", err)
	}

	shortSecret := "short1!"
	if _, err := svc.Hash(shortSecret); err == nil || strings.Contains(err.Error(), shortSecret) {
		t.Fatalf("expected error without secret exposure, got %v", err)
	}

	malformedHashes := []string{
		"",
		"plaintext-password",
		"$2a$10$something",
		"$argon2id$v=18$m=4096,t=2,p=1$aaaaaaaaaaaaaaaaAAAAAA$aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		"$argon2id$v=19$m=64,t=2,p=1$aaaaaaaaaaaaaaaaAAAAAA$aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		"$argon2id$v=19$m=4096,t=2,p=1$bad-base64!$aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
	}

	for _, bad := range malformedHashes {
		ok, err := svc.Verify("Valid-Password-123", bad)
		if ok || err == nil {
			t.Errorf("Verify(%q) = (%v, %v), want (false, error)", bad, ok, err)
		}
		if err != nil && (strings.Contains(err.Error(), "Valid-Password-123") || (bad != "" && strings.Contains(err.Error(), bad))) {
			t.Errorf("error leaked secret or hash: %v", err)
		}
	}
}

func TestPasswordService_NeedsRehash(t *testing.T) {
	oldSvc, _ := NewPasswordService(testArgon2Params())
	hash, err := oldSvc.Hash("Strong-Password-123")
	if err != nil {
		t.Fatalf("Hash failed: %v", err)
	}

	if oldSvc.NeedsRehash(hash) {
		t.Error("expected NeedsRehash = false for same params")
	}

	strongerSvc, _ := NewPasswordService(DefaultArgon2Params())
	if !strongerSvc.NeedsRehash(hash) {
		t.Error("expected NeedsRehash = true when parameters increased")
	}
}

func TestNewPasswordService_Validation(t *testing.T) {
	tests := []Argon2Params{
		{MemoryKiB: 512, Iterations: 2, Parallelism: 1},
		{MemoryKiB: 4096, Iterations: 0, Parallelism: 1},
		{MemoryKiB: 4096, Iterations: 2, Parallelism: 0},
		{MemoryKiB: 4096, Iterations: 2, Parallelism: 1, SaltLength: 4},
		{MemoryKiB: 4096, Iterations: 2, Parallelism: 1, SaltLength: 16, KeyLength: 8},
	}

	for i, p := range tests {
		if _, err := NewPasswordService(p); err == nil {
			t.Errorf("case %d: expected error for invalid params %+v", i, p)
		}
	}
}
