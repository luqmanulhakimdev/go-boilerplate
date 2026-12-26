package middleware

import (
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"go-template/pkg/header"
)

// Correlation extracts X-Correlation-ID and X-Request-ID from incoming headers
// (generating UUIDs when absent), attaches them to the request context,
// and echoes them in the HTTP response headers.
func Correlation() gin.HandlerFunc {
	return func(c *gin.Context) {
		correlationID := strings.TrimSpace(c.GetHeader(header.CorrelationID))
		if correlationID == "" {
			correlationID = uuid.NewString()
		}

		requestID := strings.TrimSpace(c.GetHeader(header.RequestID))
		if requestID == "" {
			requestID = uuid.NewString()
		}

		ctx := header.WithCorrelationID(c.Request.Context(), correlationID)
		ctx = header.WithRequestID(ctx, requestID)
		c.Request = c.Request.WithContext(ctx)

		c.Writer.Header().Set(header.CorrelationID, correlationID)
		c.Writer.Header().Set(header.RequestID, requestID)

		c.Next()
	}
}
