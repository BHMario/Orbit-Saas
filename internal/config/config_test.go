package config

import (
	"os"
	"strings"
	"testing"
	"time"
)

func clearConfigEnv(t *testing.T) {
	t.Helper()
	keys := []string{
		"APP_ENV", "APP_NAME", "HTTP_ADDR", "PUBLIC_APP_URL", "API_BASE_URL", "LOG_LEVEL",
		"DATABASE_URL", "DB_MAX_CONNS", "DB_MIN_CONNS", "DB_MAX_CONN_LIFETIME",
		"DB_MAX_CONN_IDLE_TIME", "DB_CONNECT_TIMEOUT", "DB_HEALTH_CHECK_PERIOD",
		"CORS_ALLOWED_ORIGINS", "HTTP_READ_TIMEOUT", "HTTP_WRITE_TIMEOUT",
		"HTTP_IDLE_TIMEOUT", "HTTP_REQUEST_TIMEOUT", "MAX_BODY_BYTES",
		"TRUST_PROXY_HEADERS", "RATE_LIMIT_ENABLED", "RATE_LIMIT_REQUESTS", "RATE_LIMIT_WINDOW",
		"PASSWORD_HASH_MEMORY_KIB", "PASSWORD_HASH_ITERATIONS", "PASSWORD_HASH_PARALLELISM",
	}
	for _, key := range keys {
		t.Setenv(key, "")
		os.Unsetenv(key)
	}
}

func TestLoad_Defaults(t *testing.T) {
	clearConfigEnv(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}

	if cfg.AppEnv != "development" {
		t.Errorf("AppEnv = %q, want %q", cfg.AppEnv, "development")
	}
	if cfg.AppName != "orbit" {
		t.Errorf("AppName = %q, want %q", cfg.AppName, "orbit")
	}
	if cfg.HTTPAddr != ":8080" {
		t.Errorf("HTTPAddr = %q, want %q", cfg.HTTPAddr, ":8080")
	}
	if cfg.LogLevel != "debug" {
		t.Errorf("LogLevel = %q, want %q", cfg.LogLevel, "debug")
	}
	if cfg.MaxBodyBytes != 1<<20 {
		t.Errorf("MaxBodyBytes = %d, want %d", cfg.MaxBodyBytes, 1<<20)
	}
	if !cfg.RateLimitEnabled {
		t.Error("expected RateLimitEnabled = true by default")
	}
	if cfg.RateLimitRequests != 120 {
		t.Errorf("RateLimitRequests = %d, want 120", cfg.RateLimitRequests)
	}
	if len(cfg.CORSAllowedOrigins) != 1 || cfg.CORSAllowedOrigins[0] != "http://localhost:5173" {
		t.Errorf("CORSAllowedOrigins = %v, want [http://localhost:5173]", cfg.CORSAllowedOrigins)
	}
	if cfg.DBMaxConns != 20 {
		t.Errorf("DBMaxConns = %d, want 20", cfg.DBMaxConns)
	}
	if cfg.DBMinConns != 2 {
		t.Errorf("DBMinConns = %d, want 2", cfg.DBMinConns)
	}
	if cfg.DBConnectTimeout != 5*time.Second {
		t.Errorf("DBConnectTimeout = %v, want 5s", cfg.DBConnectTimeout)
	}
}

func TestLoad_CustomValues(t *testing.T) {
	clearConfigEnv(t)

	t.Setenv("APP_ENV", "production")
	t.Setenv("HTTP_ADDR", ":9090")
	t.Setenv("LOG_LEVEL", "warn")
	t.Setenv("DATABASE_URL", "postgres://test@localhost/orbit")
	t.Setenv("PUBLIC_APP_URL", "https://orbit.example.com")
	t.Setenv("CORS_ALLOWED_ORIGINS", "https://orbit.example.com, https://admin.example.com/")
	t.Setenv("DB_MAX_CONNS", "30")
	t.Setenv("DB_MIN_CONNS", "5")
	t.Setenv("DB_CONNECT_TIMEOUT", "10s")
	t.Setenv("RATE_LIMIT_REQUESTS", "60")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}

	if cfg.AppEnv != "production" {
		t.Errorf("AppEnv = %q, want %q", cfg.AppEnv, "production")
	}
	if cfg.HTTPAddr != ":9090" {
		t.Errorf("HTTPAddr = %q, want %q", cfg.HTTPAddr, ":9090")
	}
	if cfg.LogLevel != "warn" {
		t.Errorf("LogLevel = %q, want %q", cfg.LogLevel, "warn")
	}
	if len(cfg.CORSAllowedOrigins) != 2 || cfg.CORSAllowedOrigins[1] != "https://admin.example.com" {
		t.Errorf("CORSAllowedOrigins = %v", cfg.CORSAllowedOrigins)
	}
	if cfg.RateLimitRequests != 60 {
		t.Errorf("RateLimitRequests = %d, want 60", cfg.RateLimitRequests)
	}
	if cfg.DBMaxConns != 30 {
		t.Errorf("DBMaxConns = %d, want 30", cfg.DBMaxConns)
	}
	if cfg.DBMinConns != 5 {
		t.Errorf("DBMinConns = %d, want 5", cfg.DBMinConns)
	}
	if cfg.DBConnectTimeout != 10*time.Second {
		t.Errorf("DBConnectTimeout = %v, want 10s", cfg.DBConnectTimeout)
	}
}

func TestLoad_InvalidAppEnv(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("APP_ENV", "staging")

	_, err := Load()
	if err == nil {
		t.Fatal("Load() should return error for invalid APP_ENV")
	}
}

func TestLoad_InvalidLogLevel(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("APP_ENV", "development")
	t.Setenv("LOG_LEVEL", "verbose")

	_, err := Load()
	if err == nil {
		t.Fatal("Load() should return error for invalid LOG_LEVEL")
	}
}

func TestLoad_ProductionRejectsInsecureConfig(t *testing.T) {
	baseProd := func(t *testing.T) {
		clearConfigEnv(t)
		t.Setenv("APP_ENV", "production")
		t.Setenv("DATABASE_URL", "postgres://test@localhost/orbit")
		t.Setenv("PUBLIC_APP_URL", "https://orbit.example.com")
	}

	tests := []struct {
		name        string
		setup       func(t *testing.T)
		wantContain string
	}{
		{
			name: "missing database url",
			setup: func(t *testing.T) {
				t.Setenv("DATABASE_URL", "")
			},
			wantContain: "DATABASE_URL",
		},
		{
			name: "wildcard CORS rejected",
			setup: func(t *testing.T) {
				t.Setenv("CORS_ALLOWED_ORIGINS", "*")
			},
			wantContain: "wildcard",
		},
		{
			name: "non-https CORS origin rejected in production",
			setup: func(t *testing.T) {
				t.Setenv("CORS_ALLOWED_ORIGINS", "http://orbit.example.com")
			},
			wantContain: "https",
		},
		{
			name: "rate limiting disabled rejected in production",
			setup: func(t *testing.T) {
				t.Setenv("RATE_LIMIT_ENABLED", "false")
			},
			wantContain: "RATE_LIMIT_ENABLED",
		},
		{
			name: "invalid write timeout <= request timeout",
			setup: func(t *testing.T) {
				t.Setenv("HTTP_REQUEST_TIMEOUT", "20s")
				t.Setenv("HTTP_WRITE_TIMEOUT", "15s")
			},
			wantContain: "HTTP_WRITE_TIMEOUT",
		},
		{
			name: "non-positive max body bytes",
			setup: func(t *testing.T) {
				t.Setenv("MAX_BODY_BYTES", "0")
			},
			wantContain: "MAX_BODY_BYTES",
		},
		{
			name: "weak argon2 memory in production",
			setup: func(t *testing.T) {
				t.Setenv("PASSWORD_HASH_MEMORY_KIB", "4096")
			},
			wantContain: "PASSWORD_HASH_MEMORY_KIB",
		},
		{
			name: "weak argon2 iterations in production",
			setup: func(t *testing.T) {
				t.Setenv("PASSWORD_HASH_ITERATIONS", "1")
			},
			wantContain: "PASSWORD_HASH_ITERATIONS",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			baseProd(t)
			tt.setup(t)

			_, err := Load()
			if err == nil {
				t.Fatalf("Load() should fail in production for %s", tt.name)
			}
			if !strings.Contains(err.Error(), tt.wantContain) {
				t.Errorf("error %q should contain %q", err.Error(), tt.wantContain)
			}
		})
	}
}

func TestLoad_InvalidDBPoolSettings(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
	}{
		{
			name: "zero max conns",
			env:  map[string]string{"DB_MAX_CONNS": "0"},
		},
		{
			name: "min exceeds max conns",
			env:  map[string]string{"DB_MAX_CONNS": "5", "DB_MIN_CONNS": "10"},
		},
		{
			name: "invalid connect timeout",
			env:  map[string]string{"DB_CONNECT_TIMEOUT": "not-a-duration"},
		},
		{
			name: "non-positive connect timeout",
			env:  map[string]string{"DB_CONNECT_TIMEOUT": "0s"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearConfigEnv(t)
			t.Setenv("APP_ENV", "development")
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			if _, err := Load(); err == nil {
				t.Fatalf("Load() should fail for %s", tt.name)
			}
		})
	}
}

func TestConfig_EnvironmentHelpers(t *testing.T) {
	tests := []struct {
		env    string
		isDev  bool
		isProd bool
		isTest bool
	}{
		{"development", true, false, false},
		{"production", false, true, false},
		{"test", false, false, true},
	}

	for _, tt := range tests {
		cfg := &Config{AppEnv: tt.env}
		if cfg.IsDevelopment() != tt.isDev {
			t.Errorf("env=%s: IsDevelopment() = %v, want %v", tt.env, cfg.IsDevelopment(), tt.isDev)
		}
		if cfg.IsProduction() != tt.isProd {
			t.Errorf("env=%s: IsProduction() = %v, want %v", tt.env, cfg.IsProduction(), tt.isProd)
		}
		if cfg.IsTest() != tt.isTest {
			t.Errorf("env=%s: IsTest() = %v, want %v", tt.env, cfg.IsTest(), tt.isTest)
		}
	}
}
