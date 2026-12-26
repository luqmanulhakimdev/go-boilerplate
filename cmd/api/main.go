package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/segmentio/kafka-go"

	"go-template/internal/config"
	"go-template/internal/infrastructure/cache"
	"go-template/internal/infrastructure/database"
	"go-template/internal/infrastructure/messaging"
	"go-template/internal/infrastructure/scheduler"
	"go-template/internal/integration/externalapi"
	"go-template/internal/repository"
	"go-template/internal/service"
	httptransport "go-template/internal/transport/http"
	"go-template/internal/transport/http/handler"
	"go-template/pkg/jwt"
	"go-template/pkg/logger"
	"go-template/pkg/metrics"
)

func main() {
	configPath := flag.String("config", "", "path to YAML config file (optional)")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to load config: %v\n", err)
		os.Exit(1)
	}

	logger.New(cfg.Log.Level, cfg.Log.Format, cfg.App.Name)
	slog.Info("starting application",
		slog.String("env", cfg.App.Env),
		slog.String("version", cfg.App.Version),
	)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// Prometheus metrics
	appMetrics := metrics.New(prometheus.DefaultRegisterer, "go_template")

	// PostgreSQL
	db, err := database.NewPostgres(ctx, cfg.Database)
	if err != nil {
		slog.Error("failed to connect to postgres", slog.Any("error", err))
		os.Exit(1)
	}
	defer func() {
		if err := db.Close(); err != nil {
			slog.Error("failed to close postgres", slog.Any("error", err))
		}
	}()

	if cfg.Database.AutoMigrate {
		slog.Info("running database migrations")
		if err := database.RunMigrations(cfg.Database.DSN, "up"); err != nil {
			slog.Error("database migration failed", slog.Any("error", err))
			os.Exit(1)
		}
	}

	// Redis Cache
	var cacheStore cache.Store = cache.NewNoop()
	if cfg.Redis.Enabled {
		redisStore, err := cache.NewRedis(ctx, cfg.Redis)
		if err != nil {
			slog.Warn("redis unavailable, falling back to noop cache", slog.Any("error", err))
		} else {
			cacheStore = redisStore
			defer func() { _ = redisStore.Close() }()
			slog.Info("redis connected", slog.String("addr", cfg.Redis.Addr))
		}
	}

	// Kafka Publisher & Consumer
	var publisher messaging.Publisher = messaging.NewNoopPublisher()
	var kafkaConsumer *messaging.KafkaConsumer
	if cfg.Kafka.Enabled && len(cfg.Kafka.Brokers) > 0 {
		kafkaPub := messaging.NewKafkaPublisher(cfg.Kafka.Brokers, appMetrics)
		publisher = kafkaPub
		defer func() { _ = kafkaPub.Close() }()

		kafkaConsumer = messaging.NewKafkaConsumer(cfg.Kafka.Brokers, cfg.Kafka.TopicItems, cfg.Kafka.ConsumerGroup, appMetrics)
		defer func() { _ = kafkaConsumer.Close() }()

		go kafkaConsumer.Start(ctx, func(msgCtx context.Context, msg kafka.Message) error {
			slog.InfoContext(msgCtx, "consumed item event",
				slog.String("topic", msg.Topic),
				slog.String("key", string(msg.Key)),
				slog.String("payload", string(msg.Value)),
			)
			return nil
		})
	}

	// Cron Scheduler
	var sched *scheduler.Scheduler
	if cfg.Scheduler.Enabled {
		sched = scheduler.New(appMetrics)
		if err := sched.Register("heartbeat", cfg.Scheduler.HeartbeatSpec, func(jobCtx context.Context) error {
			slog.InfoContext(jobCtx, "heartbeat job tick")
			return nil
		}); err != nil {
			slog.Error("failed to register heartbeat job", slog.Any("error", err))
		}
		if err := sched.Register("daily-cleanup", cfg.Scheduler.CleanupSpec, func(jobCtx context.Context) error {
			slog.InfoContext(jobCtx, "daily cleanup job executed")
			return nil
		}); err != nil {
			slog.Error("failed to register cleanup job", slog.Any("error", err))
		}
		sched.Start()
	}

	// Application layers (Repository -> Service -> Handler)
	jwtMgr := jwt.NewManager(cfg.JWT.Secret, cfg.JWT.Issuer, cfg.JWT.AccessTTL, cfg.JWT.RefreshTTL)
	extClient := externalapi.NewClient(cfg.ExternalAPI)

	userRepo := repository.NewUserRepository(db)
	itemRepo := repository.NewItemRepository(db)

	authSvc := service.NewAuthService(userRepo, jwtMgr)
	itemSvc := service.NewItemService(itemRepo, cacheStore, publisher, extClient, cfg.Kafka.TopicItems, cfg.Redis.DefaultTTL)

	healthHandler := handler.NewHealthHandler(cfg.App.Name, cfg.App.Version, db, cacheStore)
	authHandler := handler.NewAuthHandler(authSvc)
	itemHandler := handler.NewItemHandler(itemSvc)

	router := httptransport.NewRouter(httptransport.RouterDeps{
		Config:        cfg,
		JWTManager:    jwtMgr,
		CacheStore:    cacheStore,
		Metrics:       appMetrics,
		HealthHandler: healthHandler,
		AuthHandler:   authHandler,
		ItemHandler:   itemHandler,
	})

	addr := fmt.Sprintf("%s:%d", cfg.HTTP.Host, cfg.HTTP.Port)
	srv := &http.Server{
		Addr:         addr,
		Handler:      router,
		ReadTimeout:  cfg.HTTP.ReadTimeout,
		WriteTimeout: cfg.HTTP.WriteTimeout,
		IdleTimeout:  cfg.HTTP.IdleTimeout,
	}

	go func() {
		slog.Info("http server listening", slog.String("addr", addr))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("http server error", slog.Any("error", err))
			stop()
		}
	}()

	// Wait for termination signal
	<-ctx.Done()
	slog.Info("shutdown signal received, draining connections")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.HTTP.ShutdownTimeout)
	defer cancel()

	if sched != nil {
		sched.Stop(shutdownCtx)
	}
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("http server forced shutdown", slog.Any("error", err))
	}

	// Brief pause to allow background log flush
	time.Sleep(50 * time.Millisecond)
	slog.Info("application stopped cleanly")
}
