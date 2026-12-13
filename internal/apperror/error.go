// Package apperror defines typed domain and application errors that can be
// safely mapped to HTTP responses without exposing internal implementation details.
package apperror

import (
	"fmt"
	"maps"
)

// Kind classifies an error into a transport-agnostic category.
type Kind uint8

const (
	KindInternal Kind = iota
	KindBadRequest
	KindUnauthorized
	KindForbidden
	KindNotFound
	KindConflict
	KindPayloadTooLarge
	KindValidation
	KindRateLimited
)

// Error represents a structured application error.
// Code and Message are safe to expose to API clients; Err is kept for internal logging only.
type Error struct {
	Kind    Kind
	Code    string
	Message string
	Fields  map[string]string
	Err     error
}

// Error implements the error interface for server-side logging and diagnostics.
func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	if e.Err != nil {
		return fmt.Sprintf("%s: %s (%v)", e.Code, e.Message, e.Err)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// Unwrap returns the underlying wrapped error so errors.Is and errors.As work as expected.
func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// BadRequest creates a 400-class error for malformed requests or invalid parameters.
func BadRequest(code, message string) *Error {
	if code == "" {
		code = "bad_request"
	}
	return &Error{
		Kind:    KindBadRequest,
		Code:    code,
		Message: message,
	}
}

// Validation creates a 422 validation error with per-field messages.
func Validation(message string, fields map[string]string) *Error {
	if message == "" {
		message = "One or more fields require attention."
	}
	return &Error{
		Kind:    KindValidation,
		Code:    "validation_error",
		Message: message,
		Fields:  maps.Clone(fields),
	}
}

// Unauthorized creates a 401 authentication error.
func Unauthorized(code, message string) *Error {
	if code == "" {
		code = "unauthorized"
	}
	if message == "" {
		message = "Authentication is required."
	}
	return &Error{
		Kind:    KindUnauthorized,
		Code:    code,
		Message: message,
	}
}

// Forbidden creates a 403 authorization error.
func Forbidden(code, message string) *Error {
	if code == "" {
		code = "forbidden"
	}
	if message == "" {
		message = "You do not have permission to perform this action."
	}
	return &Error{
		Kind:    KindForbidden,
		Code:    code,
		Message: message,
	}
}

// NotFound creates a 404 resource-not-found error.
func NotFound(code, message string) *Error {
	if code == "" {
		code = "not_found"
	}
	if message == "" {
		message = "The requested resource was not found."
	}
	return &Error{
		Kind:    KindNotFound,
		Code:    code,
		Message: message,
	}
}

// Conflict creates a 409 conflict error (e.g. duplicate resource or stale version).
func Conflict(code, message string) *Error {
	if code == "" {
		code = "conflict"
	}
	if message == "" {
		message = "The request conflicts with the current state of the resource."
	}
	return &Error{
		Kind:    KindConflict,
		Code:    code,
		Message: message,
	}
}

// PayloadTooLarge creates a 413 error when the request body exceeds limits.
func PayloadTooLarge(message string) *Error {
	if message == "" {
		message = "Request body exceeds the maximum allowed size."
	}
	return &Error{
		Kind:    KindPayloadTooLarge,
		Code:    "payload_too_large",
		Message: message,
	}
}

// RateLimited creates a 429 error when rate limits are exceeded.
func RateLimited(message string) *Error {
	if message == "" {
		message = "Too many requests. Please try again later."
	}
	return &Error{
		Kind:    KindRateLimited,
		Code:    "rate_limited",
		Message: message,
	}
}

// Internal wraps an unexpected internal error while presenting a safe public message.
func Internal(err error) *Error {
	return &Error{
		Kind:    KindInternal,
		Code:    "internal_error",
		Message: "An unexpected error occurred.",
		Err:     err,
	}
}

// Wrap creates a typed *Error that wraps an underlying cause for server-side logging.
func Wrap(kind Kind, code, message string, err error) *Error {
	return &Error{
		Kind:    kind,
		Code:    code,
		Message: message,
		Err:     err,
	}
}
