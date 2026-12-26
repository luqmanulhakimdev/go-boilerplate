package scheduler

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/robfig/cron/v3"

	"go-template/pkg/header"
	"go-template/pkg/metrics"
)

// JobFunc defines a unit of scheduled work.
type JobFunc func(ctx context.Context) error

// Scheduler manages recurring background cron jobs with logging, metrics, and graceful stop.
type Scheduler struct {
	cron    *cron.Cron
	metrics *metrics.Metrics
}

// New creates a new Scheduler with panic recovery enabled.
func New(m *metrics.Metrics) *Scheduler {
	c := cron.New(
		cron.WithChain(
			cron.SkipIfStillRunning(cron.DiscardLogger),
			cron.Recover(cron.DiscardLogger),
		),
	)
	return &Scheduler{
		cron:    c,
		metrics: m,
	}
}

// Register adds a named job using a standard cron expression or descriptor (e.g. "@every 1m").
func (s *Scheduler) Register(name, spec string, fn JobFunc) error {
	_, err := s.cron.AddFunc(spec, func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()

		ctx = header.WithCorrelationID(ctx, "job-"+uuid.NewString())
		start := time.Now()

		slog.InfoContext(ctx, "scheduled job started", slog.String("job", name))
		if err := fn(ctx); err != nil {
			if s.metrics != nil {
				s.metrics.SchedulerJobsTotal.WithLabelValues(name, "error").Inc()
			}
			slog.ErrorContext(ctx, "scheduled job failed",
				slog.String("job", name),
				slog.Duration("duration", time.Since(start)),
				slog.Any("error", err),
			)
			return
		}

		if s.metrics != nil {
			s.metrics.SchedulerJobsTotal.WithLabelValues(name, "success").Inc()
		}
		slog.InfoContext(ctx, "scheduled job completed",
			slog.String("job", name),
			slog.Duration("duration", time.Since(start)),
		)
	})
	if err != nil {
		return fmt.Errorf("register job %q (%s): %w", name, spec, err)
	}
	return nil
}

// Start begins executing scheduled jobs asynchronously.
func (s *Scheduler) Start() {
	s.cron.Start()
	slog.Info("scheduler started")
}

// Stop gracefully stops the scheduler and waits for running jobs to complete or ctx to expire.
func (s *Scheduler) Stop(ctx context.Context) {
	stopCtx := s.cron.Stop()
	select {
	case <-stopCtx.Done():
		slog.Info("scheduler stopped gracefully")
	case <-ctx.Done():
		slog.Warn("scheduler stop timed out")
	}
}
