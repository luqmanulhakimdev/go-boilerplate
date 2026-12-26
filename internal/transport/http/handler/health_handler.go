package handler

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"go-template/pkg/header"
)

// Pinger checks liveness/readiness of a backing dependency.
type Pinger interface {
	PingContext(ctx context.Context) error
}

// CachePinger checks Redis readiness.
type CachePinger interface {
	Ping(ctx context.Context) error
}

// HealthHandler serves /health (liveness) and /ready (readiness) endpoints.
type HealthHandler struct {
	appName string
	version string
	db      Pinger
	cache   CachePinger
}

// NewHealthHandler constructs a HealthHandler.
func NewHealthHandler(appName, version string, db Pinger, cache CachePinger) *HealthHandler {
	return &HealthHandler{
		appName: appName,
		version: version,
		db:      db,
		cache:   cache,
	}
}

// Health returns 200 OK when the HTTP process is alive.
func (h *HealthHandler) Health(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"status":         "ok",
		"service":        h.appName,
		"version":        h.version,
		"correlation_id": header.GetCorrelationID(c.Request.Context()),
		"timestamp":      time.Now().UTC(),
	})
}

// Ready checks downstream dependencies (PostgreSQL & Redis).
func (h *HealthHandler) Ready(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()

	checks := make(map[string]string)
	healthy := true

	if h.db != nil {
		if err := h.db.PingContext(ctx); err != nil {
			checks["postgres"] = "down: " + err.Error()
			healthy = false
		} else {
			checks["postgres"] = "up"
		}
	}

	if h.cache != nil {
		if err := h.cache.Ping(ctx); err != nil {
			checks["redis"] = "down: " + err.Error()
			healthy = false
		} else {
			checks["redis"] = "up"
		}
	}

	statusCode := http.StatusOK
	statusText := "ready"
	if !healthy {
		statusCode = http.StatusServiceUnavailable
		statusText = "degraded"
	}

	c.JSON(statusCode, gin.H{
		"status":         statusText,
		"checks":         checks,
		"correlation_id": header.GetCorrelationID(c.Request.Context()),
		"timestamp":      time.Now().UTC(),
	})
}
