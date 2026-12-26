package http

import (
	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"go-template/internal/config"
	"go-template/internal/domain"
	"go-template/internal/infrastructure/cache"
	"go-template/internal/transport/http/handler"
	"go-template/internal/transport/http/middleware"
	"go-template/pkg/apperror"
	"go-template/pkg/jwt"
	"go-template/pkg/metrics"
	"go-template/pkg/response"
)

// RouterDeps bundles all dependencies required to construct the Gin router.
type RouterDeps struct {
	Config        *config.Config
	JWTManager    *jwt.Manager
	CacheStore    cache.Store
	Metrics       *metrics.Metrics
	HealthHandler *handler.HealthHandler
	AuthHandler   *handler.AuthHandler
	ItemHandler   *handler.ItemHandler
}

// NewRouter builds and configures the Gin engine with middlewares and routes.
func NewRouter(deps RouterDeps) *gin.Engine {
	if deps.Config.App.Env == "production" {
		gin.SetMode(gin.ReleaseMode)
	}

	r := gin.New()

	// Global middlewares
	r.Use(
		middleware.Correlation(),
		middleware.Recovery(),
		middleware.Logger(),
		middleware.SecurityHeaders(),
		middleware.CORS(deps.Config.CORS),
		middleware.Metrics(deps.Metrics),
	)

	if deps.Config.RateLimit.Enabled {
		r.Use(middleware.RateLimiter(
			deps.Config.RateLimit.RequestsPerSecond,
			deps.Config.RateLimit.Burst,
		))
	}

	// Custom 404 & 405 handlers
	r.NoRoute(func(c *gin.Context) {
		response.Error(c, apperror.NotFound("endpoint not found"))
	})
	r.NoMethod(func(c *gin.Context) {
		response.Error(c, apperror.BadRequest("method not allowed"))
	})

	// System & Observability endpoints
	r.GET("/health", deps.HealthHandler.Health)
	r.GET("/ready", deps.HealthHandler.Ready)
	r.GET("/metrics", gin.WrapH(promhttp.Handler()))

	// API v1
	v1 := r.Group("/api/v1")
	{
		// Public auth endpoints
		auth := v1.Group("/auth")
		{
			auth.POST("/register", deps.AuthHandler.Register)
			auth.POST("/login", deps.AuthHandler.Login)
			auth.POST("/refresh", deps.AuthHandler.Refresh)
		}

		// Protected endpoints (JWT required)
		protected := v1.Group("")
		protected.Use(middleware.Authenticate(deps.JWTManager))
		if deps.Config.Idempotency.Enabled {
			protected.Use(middleware.Idempotency(deps.CacheStore, deps.Config.Idempotency.TTL))
		}
		{
			protected.GET("/auth/me", deps.AuthHandler.Me)

			// Items CRUD
			items := protected.Group("/items")
			{
				items.GET("", deps.ItemHandler.List)
				items.GET("/:id", deps.ItemHandler.GetByID)
				items.POST("", deps.ItemHandler.Create)
				items.PUT("/:id", deps.ItemHandler.Update)
				items.DELETE("/:id", deps.ItemHandler.Delete)
			}

			// External API Integration example
			integrations := protected.Group("/integrations")
			{
				integrations.GET("/posts/:id", deps.ItemHandler.ExternalPost)
			}

			// Admin-only routes (RBAC)
			admin := protected.Group("/admin")
			admin.Use(middleware.RequireRoles(domain.RoleAdmin))
			{
				admin.GET("/users", deps.AuthHandler.ListUsers)
			}
		}
	}

	return r
}
