package middleware

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go-template/internal/infrastructure/cache"
	"go-template/pkg/header"
	"go-template/pkg/jwt"
)

func init() {
	gin.SetMode(gin.TestMode)
}

func TestCorrelationMiddleware(t *testing.T) {
	r := gin.New()
	r.Use(Correlation())
	r.GET("/ping", func(c *gin.Context) {
		c.String(http.StatusOK, header.GetCorrelationID(c.Request.Context()))
	})

	// Generated when absent
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	r.ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.NotEmpty(t, w.Header().Get(header.CorrelationID))
	assert.Equal(t, w.Header().Get(header.CorrelationID), w.Body.String())

	// Preserved when provided
	w2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodGet, "/ping", nil)
	req2.Header.Set(header.CorrelationID, "custom-cid-999")
	r.ServeHTTP(w2, req2)
	assert.Equal(t, "custom-cid-999", w2.Header().Get(header.CorrelationID))
	assert.Equal(t, "custom-cid-999", w2.Body.String())
}

func TestRecoveryMiddleware(t *testing.T) {
	r := gin.New()
	r.Use(Correlation(), Recovery())
	r.GET("/panic", func(_ *gin.Context) {
		panic("boom")
	})

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/panic", nil))
	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assert.Contains(t, w.Body.String(), "INTERNAL_SERVER_ERROR")
}

func TestAuthAndRBACMiddleware(t *testing.T) {
	jwtMgr := jwt.NewManager("secret", "go-template", time.Minute, time.Hour)
	userPair, err := jwtMgr.GenerateTokenPair("u1", "user@example.com", "user")
	require.NoError(t, err)
	adminPair, err := jwtMgr.GenerateTokenPair("a1", "admin@example.com", "admin")
	require.NoError(t, err)

	r := gin.New()
	r.Use(Authenticate(jwtMgr))
	r.GET("/admin", RequireRoles("admin"), func(c *gin.Context) {
		c.String(http.StatusOK, "welcome admin")
	})

	// Missing token -> 401
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, httptest.NewRequest(http.MethodGet, "/admin", nil))
	assert.Equal(t, http.StatusUnauthorized, w1.Code)

	// User role -> 403
	w2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodGet, "/admin", nil)
	req2.Header.Set(header.Authorization, "Bearer "+userPair.AccessToken)
	r.ServeHTTP(w2, req2)
	assert.Equal(t, http.StatusForbidden, w2.Code)

	// Admin role -> 200
	w3 := httptest.NewRecorder()
	req3 := httptest.NewRequest(http.MethodGet, "/admin", nil)
	req3.Header.Set(header.Authorization, "Bearer "+adminPair.AccessToken)
	r.ServeHTTP(w3, req3)
	assert.Equal(t, http.StatusOK, w3.Code)
	assert.Equal(t, "welcome admin", w3.Body.String())
}

func TestIdempotencyMiddleware(t *testing.T) {
	mr, err := miniredis.Run()
	require.NoError(t, err)
	defer mr.Close()

	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	store := cache.NewRedisFromClient(rdb, time.Minute)
	defer func() { _ = store.Close() }()

	var execCount atomic.Int32
	r := gin.New()
	r.Use(Idempotency(store, time.Minute))
	r.POST("/orders", func(c *gin.Context) {
		n := execCount.Add(1)
		c.JSON(http.StatusCreated, gin.H{"order_num": n})
	})

	// First request executes handler
	w1 := httptest.NewRecorder()
	req1 := httptest.NewRequest(http.MethodPost, "/orders", nil)
	req1.Header.Set(header.IdempotencyKey, "idem-key-001")
	r.ServeHTTP(w1, req1)
	assert.Equal(t, http.StatusCreated, w1.Code)
	assert.Empty(t, w1.Header().Get(header.IdempotentReply))
	assert.Equal(t, int32(1), execCount.Load())

	// Second request with same key replays response without re-executing handler
	w2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodPost, "/orders", nil)
	req2.Header.Set(header.IdempotencyKey, "idem-key-001")
	r.ServeHTTP(w2, req2)
	assert.Equal(t, http.StatusCreated, w2.Code)
	assert.Equal(t, "true", w2.Header().Get(header.IdempotentReply))
	assert.Equal(t, w1.Body.String(), w2.Body.String())
	assert.Equal(t, int32(1), execCount.Load())
}

func TestRateLimiterMiddleware(t *testing.T) {
	r := gin.New()
	r.Use(RateLimiter(1, 2))
	r.GET("/limited", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	for i := 0; i < 2; i++ {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/limited", nil))
		assert.Equal(t, http.StatusOK, w.Code)
	}

	w3 := httptest.NewRecorder()
	r.ServeHTTP(w3, httptest.NewRequest(http.MethodGet, "/limited", nil))
	assert.Equal(t, http.StatusTooManyRequests, w3.Code)
}
