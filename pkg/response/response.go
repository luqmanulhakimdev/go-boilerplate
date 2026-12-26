package response

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"

	"go-template/pkg/apperror"
	"go-template/pkg/header"
	"go-template/pkg/helper"
)

// Envelope is the standard API JSON response structure.
type Envelope struct {
	Success       bool             `json:"success"`
	Message       string           `json:"message,omitempty"`
	Data          any              `json:"data,omitempty"`
	Meta          *helper.PageMeta `json:"meta,omitempty"`
	Error         *ErrorBody       `json:"error,omitempty"`
	CorrelationID string           `json:"correlation_id,omitempty"`
	Timestamp     time.Time        `json:"timestamp"`
}

// ErrorBody holds structured error details in the response envelope.
type ErrorBody struct {
	Code    string                `json:"code"`
	Message string                `json:"message"`
	Details []apperror.FieldError `json:"details,omitempty"`
}

// OK writes a 200 JSON success response.
func OK(c *gin.Context, message string, data any) {
	writeSuccess(c, http.StatusOK, message, data, nil)
}

// Created writes a 201 JSON success response.
func Created(c *gin.Context, message string, data any) {
	writeSuccess(c, http.StatusCreated, message, data, nil)
}

// Paginated writes a 200 JSON success response with pagination metadata.
func Paginated(c *gin.Context, message string, data any, meta helper.PageMeta) {
	writeSuccess(c, http.StatusOK, message, data, &meta)
}

// NoContent writes a 204 No Content response.
func NoContent(c *gin.Context) {
	c.Status(http.StatusNoContent)
}

func writeSuccess(c *gin.Context, status int, message string, data any, meta *helper.PageMeta) {
	c.JSON(status, Envelope{
		Success:       true,
		Message:       message,
		Data:          data,
		Meta:          meta,
		CorrelationID: header.GetCorrelationID(c.Request.Context()),
		Timestamp:     time.Now().UTC(),
	})
}

// Error converts any error (including validator.ValidationErrors or *apperror.AppError)
// into a consistent JSON error response.
func Error(c *gin.Context, err error) {
	var valErrs validator.ValidationErrors
	if errors.As(err, &valErrs) {
		details := make([]apperror.FieldError, 0, len(valErrs))
		for _, fe := range valErrs {
			details = append(details, apperror.FieldError{
				Field:   strings.ToLower(fe.Field()),
				Message: formatValidationMessage(fe),
			})
		}
		err = apperror.Validation(details)
	}

	appErr := apperror.AsAppError(err)
	if appErr.HTTPStatus >= http.StatusInternalServerError {
		slog.ErrorContext(c.Request.Context(), "internal server error",
			slog.String("code", appErr.Code),
			slog.Any("error", appErr.Err),
		)
	}

	c.JSON(appErr.HTTPStatus, Envelope{
		Success: false,
		Error: &ErrorBody{
			Code:    appErr.Code,
			Message: appErr.Message,
			Details: appErr.Details,
		},
		CorrelationID: header.GetCorrelationID(c.Request.Context()),
		Timestamp:     time.Now().UTC(),
	})
}

func formatValidationMessage(fe validator.FieldError) string {
	switch fe.Tag() {
	case "required":
		return "is required"
	case "email":
		return "must be a valid email address"
	case "min":
		return fmt.Sprintf("must be at least %s", fe.Param())
	case "max":
		return fmt.Sprintf("must be at most %s", fe.Param())
	case "gte":
		return fmt.Sprintf("must be greater than or equal to %s", fe.Param())
	case "lte":
		return fmt.Sprintf("must be less than or equal to %s", fe.Param())
	case "oneof":
		return fmt.Sprintf("must be one of [%s]", fe.Param())
	default:
		return fmt.Sprintf("failed validation on tag '%s'", fe.Tag())
	}
}
