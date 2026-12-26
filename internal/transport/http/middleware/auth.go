package middleware

import (
	"strings"

	"github.com/gin-gonic/gin"

	"go-template/pkg/apperror"
	"go-template/pkg/header"
	"go-template/pkg/jwt"
	"go-template/pkg/response"
)

// Authenticate validates the Bearer JWT access token and injects user metadata into the request context.
func Authenticate(jwtMgr *jwt.Manager) gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := strings.TrimSpace(c.GetHeader(header.Authorization))
		if authHeader == "" {
			response.Error(c, apperror.Unauthorized("missing authorization header"))
			c.Abort()
			return
		}

		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || strings.TrimSpace(parts[1]) == "" {
			response.Error(c, apperror.Unauthorized("invalid authorization header format, expected 'Bearer <token>'"))
			c.Abort()
			return
		}

		claims, err := jwtMgr.Verify(strings.TrimSpace(parts[1]), jwt.TokenTypeAccess)
		if err != nil {
			response.Error(c, apperror.Unauthorized("invalid or expired access token", err))
			c.Abort()
			return
		}

		ctx := header.WithUser(c.Request.Context(), claims.UserID, claims.Email, claims.Role)
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	}
}

// RequireRoles enforces Role-Based Access Control (RBAC) for authenticated users.
func RequireRoles(allowedRoles ...string) gin.HandlerFunc {
	allowed := make(map[string]struct{}, len(allowedRoles))
	for _, r := range allowedRoles {
		allowed[strings.ToLower(strings.TrimSpace(r))] = struct{}{}
	}

	return func(c *gin.Context) {
		role := strings.ToLower(header.GetUserRole(c.Request.Context()))
		if role == "" {
			response.Error(c, apperror.Unauthorized("authentication required"))
			c.Abort()
			return
		}

		if _, ok := allowed[role]; !ok {
			response.Error(c, apperror.Forbidden("insufficient permissions for this resource"))
			c.Abort()
			return
		}

		c.Next()
	}
}
