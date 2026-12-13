// Package validation provides shared input validation helpers that produce
// structured field-level validation errors.
package validation

import (
	"fmt"
	"net/mail"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/BHMario/orbit/internal/apperror"
)

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// Validator collects per-field validation errors.
type Validator struct {
	fields map[string]string
}

// New creates an empty Validator.
func New() *Validator {
	return &Validator{
		fields: make(map[string]string),
	}
}

// AddError records an error message for field if no error has already been recorded for it.
func (v *Validator) AddError(field, message string) {
	if _, exists := v.fields[field]; !exists {
		v.fields[field] = message
	}
}

// Check adds an error for field if ok is false.
func (v *Validator) Check(ok bool, field, message string) {
	if !ok {
		v.AddError(field, message)
	}
}

// RequiredString validates that value is non-empty after trimming whitespace and,
// if maxLen > 0, does not exceed maxLen runes. Returns the trimmed string.
func (v *Validator) RequiredString(field, value string, maxLen int) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		v.AddError(field, "This field is required.")
		return trimmed
	}
	if maxLen > 0 && utf8.RuneCountInString(trimmed) > maxLen {
		v.AddError(field, fmt.Sprintf("Must not exceed %d characters.", maxLen))
	}
	return trimmed
}

// MaxLength validates that value does not exceed maxLen runes.
func (v *Validator) MaxLength(field, value string, maxLen int) {
	if maxLen > 0 && utf8.RuneCountInString(value) > maxLen {
		v.AddError(field, fmt.Sprintf("Must not exceed %d characters.", maxLen))
	}
}

// MinLength validates that value has at least minLen runes.
func (v *Validator) MinLength(field, value string, minLen int) {
	if utf8.RuneCountInString(value) < minLen {
		v.AddError(field, fmt.Sprintf("Must be at least %d characters.", minLen))
	}
}

// OneOf validates that value matches one of the allowed values.
func (v *Validator) OneOf(field, value string, allowed ...string) {
	if !slices.Contains(allowed, value) {
		v.AddError(field, fmt.Sprintf("Must be one of: %s.", strings.Join(allowed, ", ")))
	}
}

// Email validates a normalized email address without display name or excessive length.
func (v *Validator) Email(field, value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		v.AddError(field, "Email is required.")
		return ""
	}
	if len(trimmed) > 254 {
		v.AddError(field, "Email must not exceed 254 characters.")
		return trimmed
	}
	addr, err := mail.ParseAddress(trimmed)
	if err != nil || addr.Name != "" || addr.Address != trimmed || !strings.Contains(trimmed, "@") {
		v.AddError(field, "Must be a valid email address.")
		return trimmed
	}
	parts := strings.Split(trimmed, "@")
	if len(parts) != 2 || !strings.Contains(parts[1], ".") || strings.HasPrefix(parts[1], ".") || strings.HasSuffix(parts[1], ".") {
		v.AddError(field, "Must be a valid email address.")
		return trimmed
	}
	return strings.ToLower(trimmed)
}

// Slug validates a URL-safe slug (lowercase ASCII letters, digits, and single hyphens).
func (v *Validator) Slug(field, value string, minLen, maxLen int) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		v.AddError(field, "Slug is required.")
		return ""
	}
	if len(trimmed) < minLen || len(trimmed) > maxLen {
		v.AddError(field, fmt.Sprintf("Slug must be between %d and %d characters.", minLen, maxLen))
		return trimmed
	}
	if !slugPattern.MatchString(trimmed) {
		v.AddError(field, "Slug may only contain lowercase letters, numbers, and hyphens.")
		return trimmed
	}
	return trimmed
}

// UUID validates that value parses as a non-nil UUID.
func (v *Validator) UUID(field, value string) (uuid.UUID, bool) {
	trimmed := strings.TrimSpace(value)
	id, err := uuid.Parse(trimmed)
	if err != nil || id == uuid.Nil {
		v.AddError(field, "Must be a valid UUID.")
		return uuid.Nil, false
	}
	return id, true
}

// Valid reports whether any validation errors were recorded.
func (v *Validator) Valid() bool {
	return len(v.fields) == 0
}

// Err returns nil if valid, or an *apperror.Error (KindValidation) with all recorded fields.
func (v *Validator) Err() error {
	if v.Valid() {
		return nil
	}
	return apperror.Validation("One or more fields require attention.", v.fields)
}
