package middleware

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"go-template/internal/infrastructure/cache"
	"go-template/pkg/apperror"
	"go-template/pkg/header"
	"go-template/pkg/response"
)

type cachedResponse struct {
	Status      int    `json:"status"`
	ContentType string `json:"content_type"`
	Body        []byte `json:"body"`
}

type bodyCaptureWriter struct {
	gin.ResponseWriter
	body *bytes.Buffer
}

func (w *bodyCaptureWriter) Write(b []byte) (int, error) {
	w.body.Write(b)
	return w.ResponseWriter.Write(b)
}

func (w *bodyCaptureWriter) WriteString(s string) (int, error) {
	w.body.WriteString(s)
	return w.ResponseWriter.WriteString(s)
}

// Idempotency enforces request idempotency for mutating HTTP methods (POST, PUT, PATCH)
// when the client supplies an Idempotency-Key header.
func Idempotency(store cache.Store, ttl time.Duration) gin.HandlerFunc {
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}

	return func(c *gin.Context) {
		if store == nil {
			c.Next()
			return
		}

		switch c.Request.Method {
		case http.MethodPost, http.MethodPut, http.MethodPatch:
		default:
			c.Next()
			return
		}

		idemKey := strings.TrimSpace(c.GetHeader(header.IdempotencyKey))
		if idemKey == "" {
			c.Next()
			return
		}

		ctx := c.Request.Context()
		scopeKey := fmt.Sprintf("idempotency:%s:%s:%s", c.Request.Method, c.FullPath(), idemKey)
		lockKey := scopeKey + ":lock"

		// 1. Check if a completed response already exists.
		if raw, err := store.Get(ctx, scopeKey); err == nil {
			var cached cachedResponse
			if unmarshalErr := json.Unmarshal(raw, &cached); unmarshalErr == nil {
				c.Header(header.IdempotentReply, "true")
				contentType := cached.ContentType
				if contentType == "" {
					contentType = "application/json; charset=utf-8"
				}
				c.Data(cached.Status, contentType, cached.Body)
				c.Abort()
				return
			}
		} else if !errors.Is(err, cache.ErrCacheMiss) {
			// If cache is degraded, fail open so requests still succeed.
			c.Next()
			return
		}

		// 2. Acquire a short-lived lock to prevent concurrent duplicate execution.
		locked, err := store.SetNX(ctx, lockKey, []byte("1"), 30*time.Second)
		if err == nil && !locked {
			response.Error(c, apperror.Conflict("a request with this Idempotency-Key is currently in progress"))
			c.Abort()
			return
		}
		defer func() {
			_ = store.Delete(ctx, lockKey)
		}()

		// 3. Execute handler while capturing the response.
		capture := &bodyCaptureWriter{
			ResponseWriter: c.Writer,
			body:           bytes.NewBuffer(nil),
		}
		c.Writer = capture

		c.Next()

		// 4. Cache successful and deterministic 4xx responses (do not cache 5xx).
		status := capture.Status()
		if status < http.StatusInternalServerError {
			entry := cachedResponse{
				Status:      status,
				ContentType: capture.Header().Get(header.ContentType),
				Body:        capture.body.Bytes(),
			}
			if raw, marshalErr := json.Marshal(entry); marshalErr == nil {
				_ = store.Set(ctx, scopeKey, raw, ttl)
			}
		}
	}
}
