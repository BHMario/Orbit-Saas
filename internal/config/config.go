// Package config loads and validates application configuration from environment variables.
// Missing critical variables cause the application to fail fast at startup.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	defaultDBMaxConns          int32 = 20
	defaultDBMinConns          int32 = 2
	defaultDBMaxConnLifetime         = 30 * time.Minute
	defaultDBMaxConnIdleTime         = 5 * time.Minute
	defaultDBConnectTimeout          = 5 * time.Second
	defaultDBHealthCheckPeriod       = 1 * time.Minute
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

	// DatabaseURL is the PostgreSQL connection string.
	DatabaseURL string
	// DBMaxConns is the maximum number of connections in the pool.
	DBMaxConns int32
	// DBMinConns is the minimum number of connections kept in the pool.
	DBMinConns int32
	// DBMaxConnLifetime is the maximum lifetime of a pooled connection.
	DBMaxConnLifetime time.Duration
	// DBMaxConnIdleTime is the maximum idle time before closing a pooled connection.
	DBMaxConnIdleTime time.Duration
	// DBConnectTimeout is the timeout applied when establishing new DB connections.
	DBConnectTimeout time.Duration
	// DBHealthCheckPeriod is the interval between idle connection health checks.
	DBHealthCheckPeriod time.Duration
}

// Load reads configuration from environment variables and returns a validated Config.
// It returns an error listing all missing or invalid variables.
func Load() (*Config, error) {
	var parseErrs []string

	dbMaxConns, err := getEnvInt32("DB_MAX_CONNS", defaultDBMaxConns)
	if err != nil {
		parseErrs = append(parseErrs, err.Error())
	}

	dbMinConns, err := getEnvInt32("DB_MIN_CONNS", defaultDBMinConns)
	if err != nil {
		parseErrs = append(parseErrs, err.Error())
	}

	dbMaxConnLifetime, err := getEnvDuration("DB_MAX_CONN_LIFETIME", defaultDBMaxConnLifetime)
	if err != nil {
		parseErrs = append(parseErrs, err.Error())
	}

	dbMaxConnIdleTime, err := getEnvDuration("DB_MAX_CONN_IDLE_TIME", defaultDBMaxConnIdleTime)
	if err != nil {
		parseErrs = append(parseErrs, err.Error())
	}

	dbConnectTimeout, err := getEnvDuration("DB_CONNECT_TIMEOUT", defaultDBConnectTimeout)
	if err != nil {
		parseErrs = append(parseErrs, err.Error())
	}

	dbHealthCheckPeriod, err := getEnvDuration("DB_HEALTH_CHECK_PERIOD", defaultDBHealthCheckPeriod)
	if err != nil {
		parseErrs = append(parseErrs, err.Error())
	}

	cfg := &Config{
		AppEnv:              getEnvOrDefault("APP_ENV", "development"),
		AppName:             getEnvOrDefault("APP_NAME", "orbit"),
		HTTPAddr:            getEnvOrDefault("HTTP_ADDR", ":8080"),
		PublicAppURL:        getEnvOrDefault("PUBLIC_APP_URL", "http://localhost:5173"),
		APIBaseURL:          getEnvOrDefault("API_BASE_URL", "http://localhost:8080/api/v1"),
		LogLevel:            getEnvOrDefault("LOG_LEVEL", "debug"),
		DatabaseURL:         os.Getenv("DATABASE_URL"),
		DBMaxConns:          dbMaxConns,
		DBMinConns:          dbMinConns,
		DBMaxConnLifetime:   dbMaxConnLifetime,
		DBMaxConnIdleTime:   dbMaxConnIdleTime,
		DBConnectTimeout:    dbConnectTimeout,
		DBHealthCheckPeriod: dbHealthCheckPeriod,
	}

	if err := cfg.validate(parseErrs); err != nil {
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

func (c *Config) validate(errs []string) error {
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

	// Validate DB pool settings
	if c.DBMaxConns < 1 {
		errs = append(errs, fmt.Sprintf("DB_MAX_CONNS must be >= 1; got %d", c.DBMaxConns))
	}
	if c.DBMinConns < 0 {
		errs = append(errs, fmt.Sprintf("DB_MIN_CONNS must be >= 0; got %d", c.DBMinConns))
	}
	if c.DBMaxConns >= 1 && c.DBMinConns > c.DBMaxConns {
		errs = append(errs, fmt.Sprintf("DB_MIN_CONNS (%d) cannot exceed DB_MAX_CONNS (%d)", c.DBMinConns, c.DBMaxConns))
	}
	if c.DBConnectTimeout <= 0 {
		errs = append(errs, "DB_CONNECT_TIMEOUT must be positive")
	}
	if c.DBMaxConnLifetime <= 0 {
		errs = append(errs, "DB_MAX_CONN_LIFETIME must be positive")
	}
	if c.DBMaxConnIdleTime <= 0 {
		errs = append(errs, "DB_MAX_CONN_IDLE_TIME must be positive")
	}
	if c.DBHealthCheckPeriod <= 0 {
		errs = append(errs, "DB_HEALTH_CHECK_PERIOD must be positive")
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

func getEnvInt32(key string, defaultValue int32) (int32, error) {
	v := os.Getenv(key)
	if v == "" {
		return defaultValue, nil
	}
	parsed, err := strconv.ParseInt(v, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("%s must be a valid 32-bit integer; got %q", key, v)
	}
	return int32(parsed), nil
}

func getEnvDuration(key string, defaultValue time.Duration) (time.Duration, error) {
	v := os.Getenv(key)
	if v == "" {
		return defaultValue, nil
	}
	parsed, err := time.ParseDuration(v)
	if err != nil {
		return 0, fmt.Errorf("%s must be a valid duration (e.g. 5s, 30m); got %q", key, v)
	}
	return parsed, nil
}
