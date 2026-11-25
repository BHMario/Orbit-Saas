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

	"github.com/BHMario/orbit/internal/config"
	"github.com/BHMario/orbit/internal/http/server"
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

	// --- Create HTTP server ---
	srv := server.New(cfg, logger)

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

	// Wait for shutdown to finish.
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
