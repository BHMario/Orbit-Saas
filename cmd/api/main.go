package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/BHMario/orbit/internal/auth"
	"github.com/BHMario/orbit/internal/config"
	"github.com/BHMario/orbit/internal/http/handlers"
	"github.com/BHMario/orbit/internal/http/server"
	"github.com/BHMario/orbit/internal/persistence"
	"github.com/BHMario/orbit/internal/persistence/sqlcdb"
)

func main() {
	// --- Load configuration ---
	cfg, err := config.Load()
	if err != nil {
		slog.Error("failed to load configuration", "error", err)
		os.Exit(1)
	}

	// --- Set up structured logger ---
	logger := newLogger(cfg.LogLevel)
	slog.SetDefault(logger)

	logger.Info("starting Orbit API server",
		"app_env", cfg.AppEnv,
		"http_addr", cfg.HTTPAddr,
	)

	// --- Connect to PostgreSQL ---
	pool, err := persistence.NewPool(context.Background(), persistence.PoolConfig{
		URL:               cfg.DatabaseURL,
		MaxConns:          cfg.DBMaxConns,
		MinConns:          cfg.DBMinConns,
		MaxConnLifetime:   cfg.DBMaxConnLifetime,
		MaxConnIdleTime:   cfg.DBMaxConnIdleTime,
		ConnectTimeout:    cfg.DBConnectTimeout,
		HealthCheckPeriod: cfg.DBHealthCheckPeriod,
	})
	if err != nil {
		logger.Error("failed to initialize database pool", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	logger.Info("connected to PostgreSQL",
		"max_conns", cfg.DBMaxConns,
		"min_conns", cfg.DBMinConns,
	)

	// --- Assemble domain services and handlers ---
	pwService, err := auth.NewPasswordService(auth.Argon2Params{
		MemoryKiB:   cfg.PasswordHashMemoryKiB,
		Iterations:  cfg.PasswordHashIterations,
		Parallelism: cfg.PasswordHashParallelism,
		SaltLength:  auth.DefaultArgon2SaltLength,
		KeyLength:   auth.DefaultArgon2KeyLength,
	})
	if err != nil {
		logger.Error("failed to initialize password service", "error", err)
		os.Exit(1)
	}

	queries := sqlcdb.New(pool)
	userRepo, err := auth.NewRepository(queries)
	if err != nil {
		logger.Error("failed to initialize user repository", "error", err)
		os.Exit(1)
	}

	authService, err := auth.NewService(userRepo, pwService, logger)
	if err != nil {
		logger.Error("failed to initialize auth service", "error", err)
		os.Exit(1)
	}

	authHandler, err := handlers.NewAuthHandler(authService, logger)
	if err != nil {
		logger.Error("failed to initialize auth handler", "error", err)
		os.Exit(1)
	}

	// --- Create HTTP server ---
	srv := server.New(cfg, logger, server.Dependencies{
		Readiness: pool,
		Auth:      authHandler,
	})

	// --- Graceful shutdown ---
	// Listen for OS signals in a separate goroutine.
	shutdownErr := make(chan error, 1)
	go func() {
		quit := make(chan os.Signal, 1)
		signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
		sig := <-quit

		logger.Info("received shutdown signal", "signal", sig.String())

		// Give in-flight requests up to 15 seconds to complete.
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		shutdownErr <- srv.Shutdown(ctx)
	}()

	// --- Start listening ---
	logger.Info("server listening", "addr", cfg.HTTPAddr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("server error", "error", err)
		os.Exit(1)
	}

	// Wait for shutdown to finish before closing DB pool via defer.
	if err := <-shutdownErr; err != nil {
		logger.Error("shutdown error", "error", err)
		os.Exit(1)
	}

	logger.Info("server stopped gracefully")
}

// newLogger creates a slog.Logger with the given level string.
func newLogger(level string) *slog.Logger {
	var logLevel slog.Level
	switch level {
	case "debug":
		logLevel = slog.LevelDebug
	case "info":
		logLevel = slog.LevelInfo
	case "warn":
		logLevel = slog.LevelWarn
	case "error":
		logLevel = slog.LevelError
	default:
		logLevel = slog.LevelInfo
	}

	handler := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: logLevel,
	})

	return slog.New(handler)
}
