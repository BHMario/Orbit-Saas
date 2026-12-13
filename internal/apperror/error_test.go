package apperror

import (
	"errors"
	"strings"
	"testing"
)

func TestConstructorsAndUnwrap(t *testing.T) {
	cause := errors.New("pq: duplicate key value")

	tests := []struct {
		name     string
		err      *Error
		wantKind Kind
		wantCode string
	}{
		{"bad request", BadRequest("invalid_param", "Bad param"), KindBadRequest, "invalid_param"},
		{"unauthorized", Unauthorized("", ""), KindUnauthorized, "unauthorized"},
		{"forbidden", Forbidden("", ""), KindForbidden, "forbidden"},
		{"not found", NotFound("project_not_found", "Project not found"), KindNotFound, "project_not_found"},
		{"conflict", Conflict("version_conflict", "Stale version"), KindConflict, "version_conflict"},
		{"payload too large", PayloadTooLarge(""), KindPayloadTooLarge, "payload_too_large"},
		{"rate limited", RateLimited(""), KindRateLimited, "rate_limited"},
		{"internal", Internal(cause), KindInternal, "internal_error"},
		{"wrapped", Wrap(KindConflict, "slug_taken", "Slug taken", cause), KindConflict, "slug_taken"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.err.Kind != tt.wantKind {
				t.Errorf("Kind = %v, want %v", tt.err.Kind, tt.wantKind)
			}
			if tt.err.Code != tt.wantCode {
				t.Errorf("Code = %q, want %q", tt.err.Code, tt.wantCode)
			}
			if tt.err.Error() == "" {
				t.Error("Error() returned empty string")
			}
		})
	}

	wrapped := Wrap(KindConflict, "slug_taken", "Slug taken", cause)
	if !errors.Is(wrapped, cause) {
		t.Error("errors.Is did not match wrapped cause")
	}
	if !strings.Contains(wrapped.Error(), cause.Error()) {
		t.Errorf("Error() = %q, expected to contain %q", wrapped.Error(), cause.Error())
	}
}

func TestValidationClonesFields(t *testing.T) {
	fields := map[string]string{"title": "Title is required"}
	err := Validation("", fields)
	fields["title"] = "mutated"

	if err.Fields["title"] != "Title is required" {
		t.Errorf("Fields was not cloned; got %q", err.Fields["title"])
	}
}
