package apperror

import (
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAppErrorConstructorsAndUnwrap(t *testing.T) {
	root := errors.New("connection refused")
	err := ServiceUnavailable("upstream down", root)

	assert.Equal(t, http.StatusServiceUnavailable, err.HTTPStatus)
	assert.Equal(t, CodeServiceUnavailable, err.Code)
	assert.True(t, errors.Is(err, root))
	assert.Contains(t, err.Error(), "upstream down")

	extracted := AsAppError(err)
	require.NotNil(t, extracted)
	assert.Equal(t, CodeServiceUnavailable, extracted.Code)

	unknown := AsAppError(errors.New("raw error"))
	assert.Equal(t, http.StatusInternalServerError, unknown.HTTPStatus)
	assert.Equal(t, CodeInternalServerError, unknown.Code)
}

func TestValidationError(t *testing.T) {
	err := Validation([]FieldError{{Field: "email", Message: "must be a valid email address"}})
	assert.Equal(t, http.StatusUnprocessableEntity, err.HTTPStatus)
	assert.Len(t, err.Details, 1)
}
