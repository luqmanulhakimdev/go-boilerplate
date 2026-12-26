package logger

import (
	"context"
	"io"
	"log/slog"
	"os"
	"strings"

	"go-template/pkg/header"
)

// contextHandler wraps an slog.Handler to enrich log records with context fields.
type contextHandler struct {
	slog.Handler
}

func (h *contextHandler) Handle(ctx context.Context, r slog.Record) error {
	if cid := header.GetCorrelationID(ctx); cid != "" {
		r.AddAttrs(slog.String("correlation_id", cid))
	}
	if rid := header.GetRequestID(ctx); rid != "" {
		r.AddAttrs(slog.String("request_id", rid))
	}
	if uid := header.GetUserID(ctx); uid != "" {
		r.AddAttrs(slog.String("user_id", uid))
	}
	return h.Handler.Handle(ctx, r)
}

func (h *contextHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &contextHandler{Handler: h.Handler.WithAttrs(attrs)}
}

func (h *contextHandler) WithGroup(name string) slog.Handler {
	return &contextHandler{Handler: h.Handler.WithGroup(name)}
}

// New creates a configured *slog.Logger and sets it as the default logger.
func New(level, format, serviceName string) *slog.Logger {
	return NewWithWriter(os.Stdout, level, format, serviceName)
}

// NewWithWriter creates a configured *slog.Logger writing to w (useful for tests).
func NewWithWriter(w io.Writer, level, format, serviceName string) *slog.Logger {
	var lvl slog.Level
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "debug":
		lvl = slog.LevelDebug
	case "warn", "warning":
		lvl = slog.LevelWarn
	case "error":
		lvl = slog.LevelError
	default:
		lvl = slog.LevelInfo
	}

	opts := &slog.HandlerOptions{
		Level: lvl,
	}

	var base slog.Handler
	if strings.EqualFold(format, "text") {
		base = slog.NewTextHandler(w, opts)
	} else {
		base = slog.NewJSONHandler(w, opts)
	}

	h := &contextHandler{Handler: base}
	log := slog.New(h)
	if serviceName != "" {
		log = log.With(slog.String("service", serviceName))
	}
	slog.SetDefault(log)
	return log
}
