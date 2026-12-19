// Package config loads and validates application configuration from environment variables.
// Missing critical variables or insecure production settings cause the application to fail fast at startup.
package config

import (
	"fmt"
	"net/url"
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

	defaultHTTPReadTimeout          = 15 * time.Second
	defaultHTTPWriteTimeout         = 30 * time.Second
	defaultHTTPIdleTimeout          = 60 * time.Second
	defaultHTTPRequestTimeout       = 25 * time.Second
	defaultMaxBodyBytes       int64 = 1 << 20 // 1 MiB
	defaultRateLimitRequests        = 120
	defaultRateLimitWindow          = 1 * time.Minute

	defaultPasswordHashMemoryKiB   uint32 = 65536
	defaultPasswordHashIterations  uint32 = 3
	defaultPasswordHashParallelism uint8  = 2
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

	// HTTP timeouts and payload limits
	HTTPReadTimeout    time.Duration
	HTTPWriteTimeout   time.Duration
	HTTPIdleTimeout    time.Duration
	HTTPRequestTimeout time.Duration
	MaxBodyBytes       int64
	TrustProxyHeaders  bool

	// CORS allowlist
	CORSAllowedOrigins []string

	// Rate limiting
	RateLimitEnabled  bool
	RateLimitRequests int
	RateLimitWindow   time.Duration

	// Password hashing (Argon2id)
	PasswordHashMemoryKiB   uint32
	PasswordHashIterations  uint32
	PasswordHashParallelism uint8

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
// It returns an error listing all missing, invalid, or insecure variables.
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

	httpReadTimeout, err := getEnvDuration("HTTP_READ_TIMEOUT", defaultHTTPReadTimeout)
	if err != nil {
		parseErrs = append(parseErrs, err.Error())
	}

	httpWriteTimeout, err := getEnvDuration("HTTP_WRITE_TIMEOUT", defaultHTTPWriteTimeout)
	if err != nil {
		parseErrs = append(parseErrs, err.Error())
	}

	httpIdleTimeout, err := getEnvDuration("HTTP_IDLE_TIMEOUT", defaultHTTPIdleTimeout)
	if err != nil {
		parseErrs = append(parseErrs, err.Error())
	}

	httpRequestTimeout, err := getEnvDuration("HTTP_REQUEST_TIMEOUT", defaultHTTPRequestTimeout)
	if err != nil {
		parseErrs = append(parseErrs, err.Error())
	}

	maxBodyBytes, err := getEnvInt64("MAX_BODY_BYTES", defaultMaxBodyBytes)
	if err != nil {
		parseErrs = append(parseErrs, err.Error())
	}

	trustProxyHeaders, err := getEnvBool("TRUST_PROXY_HEADERS", false)
	if err != nil {
		parseErrs = append(parseErrs, err.Error())
	}

	rateLimitEnabled, err := getEnvBool("RATE_LIMIT_ENABLED", true)
	if err != nil {
		parseErrs = append(parseErrs, err.Error())
	}

	rateLimitRequests, err := getEnvInt("RATE_LIMIT_REQUESTS", defaultRateLimitRequests)
	if err != nil {
		parseErrs = append(parseErrs, err.Error())
	}

	rateLimitWindow, err := getEnvDuration("RATE_LIMIT_WINDOW", defaultRateLimitWindow)
	if err != nil {
		parseErrs = append(parseErrs, err.Error())
	}

	pwMemoryKiB, err := getEnvUint32("PASSWORD_HASH_MEMORY_KIB", defaultPasswordHashMemoryKiB)
	if err != nil {
		parseErrs = append(parseErrs, err.Error())
	}

	pwIterations, err := getEnvUint32("PASSWORD_HASH_ITERATIONS", defaultPasswordHashIterations)
	if err != nil {
		parseErrs = append(parseErrs, err.Error())
	}

	pwParallelism, err := getEnvUint8("PASSWORD_HASH_PARALLELISM", defaultPasswordHashParallelism)
	if err != nil {
		parseErrs = append(parseErrs, err.Error())
	}

	publicAppURL := getEnvOrDefault("PUBLIC_APP_URL", "http://localhost:5173")
	corsOrigins := parseCSVEnv("CORS_ALLOWED_ORIGINS")
	if len(corsOrigins) == 0 && publicAppURL != "" {
		corsOrigins = []string{strings.TrimRight(publicAppURL, "/")}
	}

	cfg := &Config{
		AppEnv:                  getEnvOrDefault("APP_ENV", "development"),
		AppName:                 getEnvOrDefault("APP_NAME", "orbit"),
		HTTPAddr:                getEnvOrDefault("HTTP_ADDR", ":8080"),
		PublicAppURL:            publicAppURL,
		APIBaseURL:              getEnvOrDefault("API_BASE_URL", "http://localhost:8080/api/v1"),
		LogLevel:                getEnvOrDefault("LOG_LEVEL", "debug"),
		HTTPReadTimeout:         httpReadTimeout,
		HTTPWriteTimeout:        httpWriteTimeout,
		HTTPIdleTimeout:         httpIdleTimeout,
		HTTPRequestTimeout:      httpRequestTimeout,
		MaxBodyBytes:            maxBodyBytes,
		TrustProxyHeaders:       trustProxyHeaders,
		CORSAllowedOrigins:      corsOrigins,
		RateLimitEnabled:        rateLimitEnabled,
		RateLimitRequests:       rateLimitRequests,
		RateLimitWindow:         rateLimitWindow,
		PasswordHashMemoryKiB:   pwMemoryKiB,
		PasswordHashIterations:  pwIterations,
		PasswordHashParallelism: pwParallelism,
		DatabaseURL:             os.Getenv("DATABASE_URL"),
		DBMaxConns:              dbMaxConns,
		DBMinConns:              dbMinConns,
		DBMaxConnLifetime:       dbMaxConnLifetime,
		DBMaxConnIdleTime:       dbMaxConnIdleTime,
		DBConnectTimeout:        dbConnectTimeout,
		DBHealthCheckPeriod:     dbHealthCheckPeriod,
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

	// Validate HTTP timeouts and payload limits
	if c.HTTPReadTimeout <= 0 {
		errs = append(errs, "HTTP_READ_TIMEOUT must be positive")
	}
	if c.HTTPWriteTimeout <= 0 {
		errs = append(errs, "HTTP_WRITE_TIMEOUT must be positive")
	}
	if c.HTTPIdleTimeout <= 0 {
		errs = append(errs, "HTTP_IDLE_TIMEOUT must be positive")
	}
	if c.HTTPRequestTimeout <= 0 {
		errs = append(errs, "HTTP_REQUEST_TIMEOUT must be positive")
	}
	if c.HTTPWriteTimeout > 0 && c.HTTPRequestTimeout > 0 && c.HTTPWriteTimeout <= c.HTTPRequestTimeout {
		errs = append(errs, "HTTP_WRITE_TIMEOUT must be greater than HTTP_REQUEST_TIMEOUT")
	}
	if c.MaxBodyBytes <= 0 {
		errs = append(errs, "MAX_BODY_BYTES must be positive")
	}

	// Validate rate limiting
	if c.RateLimitEnabled {
		if c.RateLimitRequests < 1 {
			errs = append(errs, fmt.Sprintf("RATE_LIMIT_REQUESTS must be >= 1; got %d", c.RateLimitRequests))
		}
		if c.RateLimitWindow <= 0 {
			errs = append(errs, "RATE_LIMIT_WINDOW must be positive")
		}
	}

	// Validate CORS allowlist origins
	for _, origin := range c.CORSAllowedOrigins {
		if origin == "*" {
			errs = append(errs, "CORS_ALLOWED_ORIGINS cannot contain wildcard '*' (explicit origins required)")
			continue
		}
		if err := validateOriginURL(origin, c.AppEnv == "production"); err != nil {
			errs = append(errs, fmt.Sprintf("invalid CORS origin %q: %v", origin, err))
		}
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

	// Validate Argon2id password hashing parameters
	if c.PasswordHashMemoryKiB < 1024 {
		errs = append(errs, fmt.Sprintf("PASSWORD_HASH_MEMORY_KIB must be >= 1024; got %d", c.PasswordHashMemoryKiB))
	}
	if c.PasswordHashIterations < 1 {
		errs = append(errs, fmt.Sprintf("PASSWORD_HASH_ITERATIONS must be >= 1; got %d", c.PasswordHashIterations))
	}
	if c.PasswordHashParallelism < 1 {
		errs = append(errs, fmt.Sprintf("PASSWORD_HASH_PARALLELISM must be >= 1; got %d", c.PasswordHashParallelism))
	}

	// In production, enforce stricter security requirements so insecure settings
	// cannot be activated silently.
	if c.AppEnv == "production" {
		if c.DatabaseURL == "" {
			errs = append(errs, "DATABASE_URL is required in production")
		}
		if c.PublicAppURL == "" {
			errs = append(errs, "PUBLIC_APP_URL is required in production")
		}
		if len(c.CORSAllowedOrigins) == 0 {
			errs = append(errs, "CORS_ALLOWED_ORIGINS (or PUBLIC_APP_URL) is required in production")
		}
		if !c.RateLimitEnabled {
			errs = append(errs, "RATE_LIMIT_ENABLED cannot be false in production")
		}
		if c.PasswordHashMemoryKiB < 19456 {
			errs = append(errs, fmt.Sprintf("PASSWORD_HASH_MEMORY_KIB must be >= 19456 in production; got %d", c.PasswordHashMemoryKiB))
		}
		if c.PasswordHashIterations < 2 {
			errs = append(errs, fmt.Sprintf("PASSWORD_HASH_ITERATIONS must be >= 2 in production; got %d", c.PasswordHashIterations))
		}
	}

	if len(errs) > 0 {
		return fmt.Errorf("configuration errors:\n  - %s", strings.Join(errs, "\n  - "))
	}

	return nil
}

func validateOriginURL(raw string, requireHTTPS bool) error {
	u, err := url.Parse(raw)
	if err != nil {
		return err
	}
	if u.Scheme == "" || u.Host == "" {
		return fmt.Errorf("must include scheme and host")
	}
	if requireHTTPS && u.Scheme != "https" {
		return fmt.Errorf("must use https in production")
	}
	if !requireHTTPS && u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("scheme must be http or https")
	}
	if u.Path != "" && u.Path != "/" {
		return fmt.Errorf("must not include a path")
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return fmt.Errorf("must not include query or fragment")
	}
	return nil
}

func parseCSVEnv(key string) []string {
	v := os.Getenv(key)
	if strings.TrimSpace(v) == "" {
		return nil
	}
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		trimmed := strings.TrimRight(strings.TrimSpace(p), "/")
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func getEnvOrDefault(key, defaultValue string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return defaultValue
}

func getEnvInt(key string, defaultValue int) (int, error) {
	v := os.Getenv(key)
	if v == "" {
		return defaultValue, nil
	}
	parsed, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("%s must be a valid integer; got %q", key, v)
	}
	return parsed, nil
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

func getEnvInt64(key string, defaultValue int64) (int64, error) {
	v := os.Getenv(key)
	if v == "" {
		return defaultValue, nil
	}
	parsed, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%s must be a valid 64-bit integer; got %q", key, v)
	}
	return parsed, nil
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

func getEnvBool(key string, defaultValue bool) (bool, error) {
	v := os.Getenv(key)
	if v == "" {
		return defaultValue, nil
	}
	parsed, err := strconv.ParseBool(v)
	if err != nil {
		return false, fmt.Errorf("%s must be a valid boolean (true/false); got %q", key, v)
	}
	return parsed, nil
}

func getEnvUint32(key string, defaultValue uint32) (uint32, error) {
	v := os.Getenv(key)
	if v == "" {
		return defaultValue, nil
	}
	parsed, err := strconv.ParseUint(v, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("%s must be a valid unsigned 32-bit integer; got %q", key, v)
	}
	return uint32(parsed), nil
}

func getEnvUint8(key string, defaultValue uint8) (uint8, error) {
	v := os.Getenv(key)
	if v == "" {
		return defaultValue, nil
	}
	parsed, err := strconv.ParseUint(v, 10, 8)
	if err != nil {
		return 0, fmt.Errorf("%s must be a valid unsigned 8-bit integer; got %q", key, v)
	}
	return uint8(parsed), nil
}
