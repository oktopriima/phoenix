// Package apperror Package app error holds errors that carry the HTTP status they should be answered with.
// Usecases return them; response.Error turns them into a JSON response.
package apperror

import (
	"errors"
	"net/http"
)

// Error is an error with an HTTP status and a message that is safe to show to the client.
type Error struct {
	Code    int
	Message string
	// Err is the underlying cause. It is logged, never sent to the client.
	Err error
}

func (e *Error) Error() string {
	if e.Err != nil {
		return e.Message + ": " + e.Err.Error()
	}
	return e.Message
}

func (e *Error) Unwrap() error {
	return e.Err
}

// Wrap attaches the underlying cause to e and returns e.
func (e *Error) Wrap(err error) *Error {
	e.Err = err
	return e
}

func New(code int, message string) *Error {
	return &Error{Code: code, Message: message}
}

func BadRequest(message string) *Error   { return New(http.StatusBadRequest, message) }
func Unauthorized(message string) *Error { return New(http.StatusUnauthorized, message) }
func Forbidden(message string) *Error    { return New(http.StatusForbidden, message) }
func NotFound(message string) *Error     { return New(http.StatusNotFound, message) }
func Conflict(message string) *Error     { return New(http.StatusConflict, message) }
func Unprocessable(message string) *Error {
	return New(http.StatusUnprocessableEntity, message)
}

// As returns the *Error in an errs chain, if any.
func As(err error) (*Error, bool) {
	if appErr, ok := errors.AsType[*Error](err); ok {
		return appErr, true
	}
	return nil, false
}
