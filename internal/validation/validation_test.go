package validation

import (
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/BHMario/orbit/internal/apperror"
)

func TestValidator_ValidInputs(t *testing.T) {
	v := New()
	title := v.RequiredString("title", "  Sprint 1  ", 100)
	v.MinLength("title", title, 3)
	v.OneOf("priority", "high", "low", "medium", "high", "urgent")
	email := v.Email("email", "  User@Example.COM ")
	slug := v.Slug("slug", "acme-corp", 2, 64)
	id, ok := v.UUID("id", uuid.NewString())

	if !v.Valid() {
		t.Fatalf("expected Valid() = true, got err: %v", v.Err())
	}
	if title != "Sprint 1" {
		t.Errorf("title = %q, want %q", title, "Sprint 1")
	}
	if email != "user@example.com" {
		t.Errorf("email = %q, want %q", email, "user@example.com")
	}
	if slug != "acme-corp" {
		t.Errorf("slug = %q, want %q", slug, "acme-corp")
	}
	if !ok || id == uuid.Nil {
		t.Errorf("expected valid UUID, got %v, ok=%v", id, ok)
	}
}

func TestValidator_InvalidInputsProduceStructuredError(t *testing.T) {
	v := New()
	v.RequiredString("title", "   ", 50)
	v.MaxLength("description", "abcdef", 3)
	v.MinLength("password", "abc", 8)
	v.OneOf("status", "unknown", "todo", "done")
	v.Email("email", "Alice <alice@example.com>")
	v.Slug("slug", "Invalid Slug!", 2, 64)
	_, ok := v.UUID("org_id", uuid.Nil.String())

	if ok {
		t.Error("expected uuid.Nil to be rejected")
	}
	if v.Valid() {
		t.Fatal("expected Valid() = false")
	}

	err := v.Err()
	var appErr *apperror.Error
	if !errors.As(err, &appErr) {
		t.Fatalf("expected *apperror.Error, got %T", err)
	}
	if appErr.Kind != apperror.KindValidation {
		t.Errorf("Kind = %v, want KindValidation", appErr.Kind)
	}

	for _, field := range []string{"title", "description", "password", "status", "email", "slug", "org_id"} {
		if appErr.Fields[field] == "" {
			t.Errorf("expected error message for field %q", field)
		}
	}
}

func TestValidator_KeepsFirstFieldError(t *testing.T) {
	v := New()
	v.AddError("name", "first error")
	v.AddError("name", "second error")

	var appErr *apperror.Error
	if !errors.As(v.Err(), &appErr) {
		t.Fatal("expected *apperror.Error")
	}
	if appErr.Fields["name"] != "first error" {
		t.Errorf("got %q, want %q", appErr.Fields["name"], "first error")
	}
}
