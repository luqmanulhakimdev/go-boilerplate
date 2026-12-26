package apperror

import (
	"errors"
	"fmt"
	"net/http"
)

// Machine-readable error codes.
const (
	CodeBadRequest          = "BAD_REQUEST"
	CodeValidationFailed    = "VALIDATION_FAILED"
	CodeUnauthorized        = "UNAUTHORIZED"
	CodeForbidden           = "FORBIDDEN"
	CodeNotFound            = "NOT_FOUND"
	CodeConflict            = "CONFLICT"
	CodeTooManyRequests     = "TOO_MANY_REQUESTS"
	CodeInternalServerError = "INTERNAL_SERVER_ERROR"
	CodeServiceUnavailable  = "SERVICE_UNAVAILABLE"
)

// FieldError represents a single field validation error.
type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// AppError represents a structured domain/application error.
type AppError struct {
	HTTPStatus int          `json:"-"`
	Code       string       `json:"code"`
	Message    string       `json:"message"`
	Details    []FieldError `json:"details,omitempty"`
	Err        error        `json:"-"`
}

// Error implements the error interface.
func (e *AppError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("%s: %s: %v", e.Code, e.Message, e.Err)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// Unwrap allows errors.Is and errors.As to inspect the wrapped error.
func (e *AppError) Unwrap() error {
	return e.Err
}

// New creates a new AppError.
func New(httpStatus int, code, message string, err error) *AppError {
	return &AppError{
		HTTPStatus: httpStatus,
		Code:       code,
		Message:    message,
		Err:        err,
	}
}

func BadRequest(message string, err ...error) *AppError {
	return New(http.StatusBadRequest, CodeBadRequest, message, firstErr(err))
}

func Validation(details []FieldError) *AppError {
	return &AppError{
		HTTPStatus: http.StatusUnprocessableEntity,
		Code:       CodeValidationFailed,
		Message:    "request validation failed",
		Details:    details,
	}
}

func Unauthorized(message string, err ...error) *AppError {
	if message == "" {
		message = "unauthorized"
	}
	return New(http.StatusUnauthorized, CodeUnauthorized, message, firstErr(err))
}

func Forbidden(message string, err ...error) *AppError {
	if message == "" {
		message = "forbidden"
	}
	return New(http.StatusForbidden, CodeForbidden, message, firstErr(err))
}

func NotFound(message string, err ...error) *AppError {
	if message == "" {
		message = "resource not found"
	}
	return New(http.StatusNotFound, CodeNotFound, message, firstErr(err))
}

func Conflict(message string, err ...error) *AppError {
	return New(http.StatusConflict, CodeConflict, message, firstErr(err))
}

func TooManyRequests(message string) *AppError {
	if message == "" {
		message = "rate limit exceeded, please try again later"
	}
	return New(http.StatusTooManyRequests, CodeTooManyRequests, message, nil)
}

func Internal(err error) *AppError {
	return New(http.StatusInternalServerError, CodeInternalServerError, "an unexpected internal error occurred", err)
}

func ServiceUnavailable(message string, err ...error) *AppError {
	if message == "" {
		message = "service temporarily unavailable"
	}
	return New(http.StatusServiceUnavailable, CodeServiceUnavailable, message, firstErr(err))
}

// AsAppError extracts an *AppError from err, wrapping unknown errors as Internal.
func AsAppError(err error) *AppError {
	if err == nil {
		return nil
	}
	var appErr *AppError
	if errors.As(err, &appErr) {
		return appErr
	}
	return Internal(err)
}

func firstErr(errs []error) error {
	if len(errs) > 0 {
		return errs[0]
	}
	return nil
}
