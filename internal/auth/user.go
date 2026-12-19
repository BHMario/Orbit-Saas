package auth

import (
	"net/mail"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/BHMario/orbit/internal/validation"
)

const (
	// MaxNameLength is the maximum length in runes for a user's display name.
	MaxNameLength = 120
	// MaxEmailLength follows RFC 5321 path limits.
	MaxEmailLength = 254
	// MaxEmailLocalLength is the maximum local-part length before '@'.
	MaxEmailLocalLength = 64
	// MinPasswordLength is the minimum accepted password length in characters.
	MinPasswordLength = 10
	// MaxPasswordLength bounds password byte length to prevent Argon2id DoS.
	MaxPasswordLength = 128
	// DefaultTimezone is assigned when a user omits a timezone.
	DefaultTimezone = "UTC"
)

// User represents a safe public/domain view of an account without credentials.
type User struct {
	ID              uuid.UUID
	Name            string
	Email           string
	EmailVerifiedAt *time.Time
	AvatarURL       *string
	Timezone        string
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// AuthRecord holds a user together with their stored Argon2id password hash
// strictly for credential verification flows.
type AuthRecord struct {
	User         User
	PasswordHash string
}

// NormalizeEmail trims surrounding whitespace and lowercases the email address.
// Case-insensitive uniqueness is also enforced by PostgreSQL CITEXT.
func NormalizeEmail(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

// ValidateEmail enforces Orbit's email policy:
//   - non-empty, <= 254 bytes
//   - no whitespace, control characters, or display names
//   - local part <= 64 chars, non-empty domain with valid dot-separated TLD (>= 2 chars)
//
// Returns the normalized lowercase email when valid.
func ValidateEmail(raw string) (string, error) {
	v := validation.New()
	normalized := validateEmailWith(v, "email", raw)
	if !v.Valid() {
		return "", v.Err()
	}
	return normalized, nil
}

func validateEmailWith(v *validation.Validator, field, raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		v.AddError(field, "Email is required.")
		return ""
	}
	if len(trimmed) > MaxEmailLength {
		v.AddError(field, "Email must not exceed 254 characters.")
		return ""
	}
	if containsControlOrWhitespace(trimmed) {
		v.AddError(field, "Must be a valid email address.")
		return ""
	}

	addr, err := mail.ParseAddress(trimmed)
	if err != nil || addr.Name != "" || addr.Address != trimmed {
		v.AddError(field, "Must be a valid email address.")
		return ""
	}

	local, domain, ok := strings.Cut(trimmed, "@")
	if !ok || local == "" || len(local) > MaxEmailLocalLength || domain == "" {
		v.AddError(field, "Must be a valid email address.")
		return ""
	}
	if strings.HasPrefix(local, ".") || strings.HasSuffix(local, ".") || strings.Contains(local, "..") {
		v.AddError(field, "Must be a valid email address.")
		return ""
	}

	labels := strings.Split(domain, ".")
	if len(labels) < 2 {
		v.AddError(field, "Email domain must include a valid top-level domain.")
		return ""
	}
	for _, lbl := range labels {
		if lbl == "" || strings.HasPrefix(lbl, "-") || strings.HasSuffix(lbl, "-") {
			v.AddError(field, "Must be a valid email address.")
			return ""
		}
	}
	tld := labels[len(labels)-1]
	if len(tld) < 2 {
		v.AddError(field, "Email domain must include a valid top-level domain.")
		return ""
	}

	return strings.ToLower(trimmed)
}

// ValidatePassword enforces Orbit's password policy without ever echoing the
// password value in error messages.
func ValidatePassword(password, email string) error {
	v := validation.New()
	validatePasswordWith(v, "password", password, email)
	return v.Err()
}

func validatePasswordWith(v *validation.Validator, field, password, email string) {
	if password == "" {
		v.AddError(field, "Password is required.")
		return
	}
	if strings.ContainsRune(password, '\x00') {
		v.AddError(field, "Password contains invalid characters.")
		return
	}
	if len(password) > MaxPasswordLength {
		v.AddError(field, "Password must not exceed 128 characters.")
		return
	}
	if utf8.RuneCountInString(password) < MinPasswordLength {
		v.AddError(field, "Password must be at least 10 characters.")
		return
	}
	if strings.TrimSpace(password) == "" {
		v.AddError(field, "Password cannot consist solely of whitespace.")
		return
	}
	if email != "" {
		normEmail := NormalizeEmail(email)
		if strings.EqualFold(password, normEmail) {
			v.AddError(field, "Password must not match your email address.")
			return
		}
		if local, _, ok := strings.Cut(normEmail, "@"); ok && len(local) >= 4 && strings.EqualFold(password, local) {
			v.AddError(field, "Password is too similar to your email address.")
			return
		}
	}
}

// ValidateRegistrationInput validates name, email, password, and timezone for account creation.
// Returns sanitized (name, email, timezone) or a structured validation *apperror.Error.
func ValidateRegistrationInput(name, email, password, timezone string) (string, string, string, error) {
	v := validation.New()
	cleanName := v.RequiredString("name", name, MaxNameLength)
	cleanEmail := validateEmailWith(v, "email", email)
	validatePasswordWith(v, "password", password, cleanEmail)

	cleanTZ := strings.TrimSpace(timezone)
	if cleanTZ == "" {
		cleanTZ = DefaultTimezone
	} else if containsControlOrWhitespace(cleanTZ) {
		v.AddError("timezone", "Must be a valid IANA timezone.")
	} else if _, err := time.LoadLocation(cleanTZ); err != nil {
		v.AddError("timezone", "Must be a valid IANA timezone.")
	}

	if !v.Valid() {
		return "", "", "", v.Err()
	}
	return cleanName, cleanEmail, cleanTZ, nil
}

func containsControlOrWhitespace(s string) bool {
	for _, r := range s {
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			return true
		}
	}
	return false
}
