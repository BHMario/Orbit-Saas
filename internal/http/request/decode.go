// Package request provides HTTP request decoding, body size enforcement, and
// base validation helpers.
package request

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/BHMario/orbit/internal/apperror"
)

// DefaultMaxBodyBytes is the default maximum JSON request body size (1 MiB).
const DefaultMaxBodyBytes int64 = 1 << 20

// Validatable can be implemented by request DTOs to perform domain/input validation
// immediately after JSON decoding.
type Validatable interface {
	Validate() error
}

// DecodeJSON decodes a single JSON object from r.Body into dst, enforcing maxBytes
// and rejecting unknown fields or trailing data.
func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any, maxBytes int64) error {
	if r == nil || r.Body == nil {
		return apperror.BadRequest("empty_body", "Request body is required.")
	}

	if maxBytes <= 0 {
		maxBytes = DefaultMaxBodyBytes
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)

	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		return mapDecodeError(err)
	}

	// Ensure there is no trailing JSON value or garbage after the first object.
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err == nil {
			return apperror.BadRequest("invalid_json", "Request body must contain a single JSON value.")
		}
		return mapDecodeError(err)
	}

	return nil
}

// DecodeAndValidate decodes the JSON request body into dst and executes dst.Validate().
func DecodeAndValidate(w http.ResponseWriter, r *http.Request, dst Validatable, maxBytes int64) error {
	if err := DecodeJSON(w, r, dst, maxBytes); err != nil {
		return err
	}
	return dst.Validate()
}

func mapDecodeError(err error) error {
	var maxBytesErr *http.MaxBytesError
	var syntaxErr *json.SyntaxError
	var typeErr *json.UnmarshalTypeError

	switch {
	case errors.As(err, &maxBytesErr):
		return apperror.PayloadTooLarge(
			fmt.Sprintf("Request body exceeds the maximum size of %d bytes.", maxBytesErr.Limit),
		)
	case errors.Is(err, io.EOF):
		return apperror.BadRequest("empty_body", "Request body must not be empty.")
	case errors.Is(err, io.ErrUnexpectedEOF):
		return apperror.BadRequest("invalid_json", "Malformed JSON request body.")
	case errors.As(err, &syntaxErr):
		return apperror.BadRequest(
			"invalid_json",
			fmt.Sprintf("Malformed JSON at byte offset %d.", syntaxErr.Offset),
		)
	case errors.As(err, &typeErr):
		if typeErr.Field != "" {
			return apperror.Validation("One or more fields have an invalid type.", map[string]string{
				typeErr.Field: "Invalid value type.",
			})
		}
		return apperror.BadRequest("invalid_json", "Request body contains an invalid value type.")
	case strings.HasPrefix(err.Error(), "json: unknown field "):
		field := strings.Trim(strings.TrimPrefix(err.Error(), "json: unknown field "), `"`)
		return apperror.BadRequest("unknown_field", fmt.Sprintf("Unknown field %q.", field))
	default:
		return apperror.BadRequest("invalid_json", "Invalid JSON request body.")
	}
}
