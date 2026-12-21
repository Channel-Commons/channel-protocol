// Package protocol holds the records, errors and credentials of the draft.
package protocol

import (
	"errors"
	"fmt"
	"net/http"
)

// Revision is the draft this implementation follows.
const Revision = "draft-2026-12-21.3"

// Revisions are those it also works with, newest first. The latest only adds an
// optional field.
var Revisions = []string{Revision, "draft-2026-12-21.2"}

// Error codes from spec/draft/records.md.
const (
	InvalidRequest      = "invalid_request"
	UnsupportedRevision = "unsupported_revision"
	Unauthenticated     = "unauthenticated"
	AccessDenied        = "access_denied"
	NotFound            = "not_found"
	Conflict            = "conflict"
	Unavailable         = "unavailable"
)

var statuses = map[string]int{
	InvalidRequest: http.StatusBadRequest, UnsupportedRevision: http.StatusBadRequest,
	Unauthenticated: http.StatusUnauthorized, AccessDenied: http.StatusForbidden,
	NotFound: http.StatusNotFound, Conflict: http.StatusConflict,
	Unavailable: http.StatusServiceUnavailable,
}

// Error is the one error object used by both interfaces.
type Error struct {
	Code      string   `json:"code"`
	Message   string   `json:"message"`
	Supported []string `json:"supported,omitempty"`
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// Status is the HTTP status for the error.
func (e *Error) Status() int {
	if s, ok := statuses[e.Code]; ok {
		return s
	}
	return http.StatusInternalServerError
}

// Errorf builds an Error.
func Errorf(code, format string, args ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...)}
}

// AsError converts any error. Unexpected errors become unavailable without
// exposing their text to the caller.
func AsError(err error) *Error {
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	return &Error{Code: Unavailable, Message: "the service could not complete the request"}
}

// Code returns the error code, or "" for nil.
func Code(err error) string {
	if err == nil {
		return ""
	}
	return AsError(err).Code
}

// ErrorBody is how an error appears on the wire.
type ErrorBody struct {
	Error *Error `json:"error"`
}
