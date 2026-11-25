// Package config loads and validates application configuration from environment variables.
// Missing critical variables cause the application to fail fast at startup.
package config

import (
	"fmt"
	"os"
	"strings"
)

// Config holds all application configuration.
// Fields are populated from environment variables and validated at startup.
type Config struct {
	// AppEnv is the runtime environment: "development", "test", or "production".
	AppEnv string
	// AppName is the application name, used in logs and headers.
	AppName string
	// HTTPAddr is the address the HTTP server listens on (e.g. ":8080").
	HTTPAddr string
	// PublicAppURL is the frontend URL, used for CORS and redirects.
	PublicAppURL string
	// APIBaseURL is the base URL for the REST API.
	APIBaseURL string
	// LogLevel controls the minimum log level: "debug", "info", "warn", "error".
	LogLevel string
	// DatabaseURL is the PostgreSQL connection string (loaded but not used until C07).
	DatabaseURL string
}

// Load reads configuration from environment variables and returns a validated Config.
// It returns an error listing all missing or invalid variables.
func Load() (*Config, error) {
	cfg := &Config{
		AppEnv:       getEnvOrDefault("APP_ENV", "development"),
		AppName:      getEnvOrDefault("APP_NAME", "orbit"),
		HTTPAddr:     getEnvOrDefault("HTTP_ADDR", ":8080"),
		PublicAppURL: getEnvOrDefault("PUBLIC_APP_URL", "http://localhost:5173"),
		APIBaseURL:   getEnvOrDefault("API_BASE_URL", "http://localhost:8080/api/v1"),
		LogLevel:     getEnvOrDefault("LOG_LEVEL", "debug"),
		DatabaseURL:  os.Getenv("DATABASE_URL"),
	}

	if err := cfg.validate(); err != nil {
		return nil, err
	}

	return cfg, nil
}

// IsDevelopment returns true if the app is running in development mode.
func (c *Config) IsDevelopment() bool {
	return c.AppEnv == "development"
}

// IsProduction returns true if the app is running in production mode.
func (c *Config) IsProduction() bool {
	return c.AppEnv == "production"
}

// IsTest returns true if the app is running in test mode.
func (c *Config) IsTest() bool {
	return c.AppEnv == "test"
}

func (c *Config) validate() error {
	var errs []string

	// Validate AppEnv
	switch c.AppEnv {
	case "development", "test", "production":
		// valid
	default:
		errs = append(errs, fmt.Sprintf("APP_ENV must be one of: development, test, production; got %q", c.AppEnv))
	}

	// Validate HTTPAddr
	if c.HTTPAddr == "" {
		errs = append(errs, "HTTP_ADDR is required")
	}

	// Validate LogLevel
	switch c.LogLevel {
	case "debug", "info", "warn", "error":
		// valid
	default:
		errs = append(errs, fmt.Sprintf("LOG_LEVEL must be one of: debug, info, warn, error; got %q", c.LogLevel))
	}

	// In production, enforce stricter requirements
	if c.AppEnv == "production" {
		if c.DatabaseURL == "" {
			errs = append(errs, "DATABASE_URL is required in production")
		}
		if c.PublicAppURL == "" {
			errs = append(errs, "PUBLIC_APP_URL is required in production")
		}
	}

	if len(errs) > 0 {
		return fmt.Errorf("configuration errors:\n  - %s", strings.Join(errs, "\n  - "))
	}

	return nil
}

func getEnvOrDefault(key, defaultValue string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return defaultValue
}
