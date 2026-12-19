package auth

import (
	"errors"
	"strings"
	"testing"

	"github.com/BHMario/orbit/internal/apperror"
)

func TestValidateEmail(t *testing.T) {
	valid := []struct {
		in   string
		want string
	}{
		{"Alice@Example.COM", "alice@example.com"},
		{"  bob.smith+orbit@sub.domain.org  ", "bob.smith+orbit@sub.domain.org"},
	}

	for _, tt := range valid {
		got, err := ValidateEmail(tt.in)
		if err != nil {
			t.Errorf("ValidateEmail(%q) returned unexpected error: %v", tt.in, err)
		}
		if got != tt.want {
			t.Errorf("ValidateEmail(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}

	invalid := []string{
		"",
		"   ",
		"not-an-email",
		"Alice <alice@example.com>",
		"alice@localhost",
		"alice@example.c",
		"alice@-example.com",
		".alice@example.com",
		"ali..ce@example.com",
		"alice@example.com\r\nBcc:evil@example.com",
		strings.Repeat("a", 65) + "@example.com",
		strings.Repeat("a", 250) + "@b.co",
	}

	for _, raw := range invalid {
		if _, err := ValidateEmail(raw); err == nil {
			t.Errorf("ValidateEmail(%q) expected error, got nil", raw)
		}
	}
}

func TestValidatePassword_PolicyAndNoSecretLeak(t *testing.T) {
	if err := ValidatePassword("ValidPass123!", "user@example.com"); err != nil {
		t.Fatalf("unexpected error for valid password: %v", err)
	}

	badPasswords := []struct {
		name     string
		password string
		email    string
	}{
		{"empty", "", "user@example.com"},
		{"too short", "Short123!", "user@example.com"},
		{"too long", strings.Repeat("a", MaxPasswordLength+1), "user@example.com"},
		{"all spaces", strings.Repeat(" ", 12), "user@example.com"},
		{"null byte", "ValidPass\x00123", "user@example.com"},
		{"equals email", "user@example.com", "USER@example.com"},
		{"equals local part", "mariodev123", "mariodev123@example.com"},
	}

	for _, tt := range badPasswords {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidatePassword(tt.password, tt.email)
			if err == nil {
				t.Fatal("expected validation error, got nil")
			}
			var appErr *apperror.Error
			if !errors.As(err, &appErr) || appErr.Kind != apperror.KindValidation {
				t.Fatalf("expected KindValidation, got %v", err)
			}
			if tt.password != "" && strings.TrimSpace(tt.password) != "" && strings.Contains(err.Error(), tt.password) {
				t.Errorf("error message leaked password: %v", err)
			}
		})
	}
}

func TestValidateRegistrationInput(t *testing.T) {
	name, email, tz, err := ValidateRegistrationInput("  Ada Lovelace ", "Ada@Orbit.Test", "Analytical-Engine-1843", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if name != "Ada Lovelace" || email != "ada@orbit.test" || tz != "UTC" {
		t.Errorf("got (%q, %q, %q)", name, email, tz)
	}

	_, _, tzCustom, err := ValidateRegistrationInput("Ada", "ada@orbit.test", "Analytical-Engine-1843", "UTC")
	if err != nil || tzCustom != "UTC" {
		t.Fatalf("expected valid timezone UTC, got (%q, %v)", tzCustom, err)
	}

	_, _, _, err = ValidateRegistrationInput("", "bad", "short", "Mars/Olympus_Mons")
	if err == nil {
		t.Fatal("expected validation error, got nil")
	}
	var appErr *apperror.Error
	if !errors.As(err, &appErr) {
		t.Fatalf("expected *apperror.Error, got %T", err)
	}
	for _, field := range []string{"name", "email", "password", "timezone"} {
		if appErr.Fields[field] == "" {
			t.Errorf("expected field error for %q", field)
		}
	}
}
