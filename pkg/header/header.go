package header

import "context"

// Standard HTTP header constants used across inbound and outbound requests.
const (
	CorrelationID   = "X-Correlation-ID"
	RequestID       = "X-Request-ID"
	IdempotencyKey  = "Idempotency-Key"
	Authorization   = "Authorization"
	ContentType     = "Content-Type"
	Accept          = "Accept"
	UserAgent       = "User-Agent"
	APIKey          = "X-API-Key"
	ForwardedFor    = "X-Forwarded-For"
	IdempotentReply = "X-Idempotent-Replayed"
)

type ctxKey string

const (
	ctxKeyCorrelationID ctxKey = "correlation_id"
	ctxKeyRequestID     ctxKey = "request_id"
	ctxKeyUserID        ctxKey = "user_id"
	ctxKeyUserRole      ctxKey = "user_role"
	ctxKeyUserEmail     ctxKey = "user_email"
)

// WithCorrelationID stores the correlation ID in the context.
func WithCorrelationID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, ctxKeyCorrelationID, id)
}

// GetCorrelationID retrieves the correlation ID from the context.
func GetCorrelationID(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	if v, ok := ctx.Value(ctxKeyCorrelationID).(string); ok {
		return v
	}
	return ""
}

// WithRequestID stores the request ID in the context.
func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, ctxKeyRequestID, id)
}

// GetRequestID retrieves the request ID from the context.
func GetRequestID(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	if v, ok := ctx.Value(ctxKeyRequestID).(string); ok {
		return v
	}
	return ""
}

// WithUser stores authenticated user metadata in the context.
func WithUser(ctx context.Context, userID, email, role string) context.Context {
	ctx = context.WithValue(ctx, ctxKeyUserID, userID)
	ctx = context.WithValue(ctx, ctxKeyUserEmail, email)
	ctx = context.WithValue(ctx, ctxKeyUserRole, role)
	return ctx
}

// GetUserID retrieves the authenticated user ID from the context.
func GetUserID(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	if v, ok := ctx.Value(ctxKeyUserID).(string); ok {
		return v
	}
	return ""
}

// GetUserEmail retrieves the authenticated user email from the context.
func GetUserEmail(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	if v, ok := ctx.Value(ctxKeyUserEmail).(string); ok {
		return v
	}
	return ""
}

// GetUserRole retrieves the authenticated user role from the context.
func GetUserRole(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	if v, ok := ctx.Value(ctxKeyUserRole).(string); ok {
		return v
	}
	return ""
}
