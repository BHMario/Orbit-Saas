package request

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/BHMario/orbit/internal/apperror"
	"github.com/BHMario/orbit/internal/validation"
)

type samplePayload struct {
	Title string `json:"title"`
	Count int    `json:"count"`
}

func (p *samplePayload) Validate() error {
	v := validation.New()
	p.Title = v.RequiredString("title", p.Title, 50)
	v.Check(p.Count >= 0, "count", "Count must be non-negative.")
	return v.Err()
}

func TestDecodeAndValidate_Success(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"title":"  Build API  ","count":3}`))
	rec := httptest.NewRecorder()

	var payload samplePayload
	if err := DecodeAndValidate(rec, req, &payload, 1024); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if payload.Title != "Build API" || payload.Count != 3 {
		t.Errorf("unexpected decoded payload: %+v", payload)
	}
}

func TestDecodeAndValidate_Errors(t *testing.T) {
	tests := []struct {
		name     string
		body     string
		maxBytes int64
		wantKind apperror.Kind
		wantCode string
	}{
		{
			name:     "empty body",
			body:     "",
			maxBytes: 1024,
			wantKind: apperror.KindBadRequest,
			wantCode: "empty_body",
		},
		{
			name:     "malformed json",
			body:     `{"title":`,
			maxBytes: 1024,
			wantKind: apperror.KindBadRequest,
			wantCode: "invalid_json",
		},
		{
			name:     "trailing json data",
			body:     `{"title":"ok"}{"extra":1}`,
			maxBytes: 1024,
			wantKind: apperror.KindBadRequest,
			wantCode: "invalid_json",
		},
		{
			name:     "unknown field",
			body:     `{"title":"ok","extra":true}`,
			maxBytes: 1024,
			wantKind: apperror.KindBadRequest,
			wantCode: "unknown_field",
		},
		{
			name:     "wrong field type",
			body:     `{"title":"ok","count":"not-a-number"}`,
			maxBytes: 1024,
			wantKind: apperror.KindValidation,
			wantCode: "validation_error",
		},
		{
			name:     "payload exceeds max bytes",
			body:     `{"title":"` + strings.Repeat("a", 200) + `"}`,
			maxBytes: 64,
			wantKind: apperror.KindPayloadTooLarge,
			wantCode: "payload_too_large",
		},
		{
			name:     "validation failure",
			body:     `{"title":"   ","count":-1}`,
			maxBytes: 1024,
			wantKind: apperror.KindValidation,
			wantCode: "validation_error",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tt.body))
			rec := httptest.NewRecorder()

			var payload samplePayload
			err := DecodeAndValidate(rec, req, &payload, tt.maxBytes)
			if err == nil {
				t.Fatal("expected error, got nil")
			}

			var appErr *apperror.Error
			if !errors.As(err, &appErr) {
				t.Fatalf("expected *apperror.Error, got %T (%v)", err, err)
			}
			if appErr.Kind != tt.wantKind {
				t.Errorf("Kind = %v, want %v", appErr.Kind, tt.wantKind)
			}
			if appErr.Code != tt.wantCode {
				t.Errorf("Code = %q, want %q", appErr.Code, tt.wantCode)
			}
		})
	}
}
