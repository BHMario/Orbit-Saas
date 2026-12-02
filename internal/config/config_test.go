package config

import (
	"os"
	"testing"
	"time"
)

func TestLoad_Defaults(t *testing.T) {
	// Clear env vars that might interfere
	for _, key := range []string{
		"APP_ENV", "HTTP_ADDR", "LOG_LEVEL", "DATABASE_URL",
		"DB_MAX_CONNS", "DB_MIN_CONNS", "DB_MAX_CONN_LIFETIME",
		"DB_MAX_CONN_IDLE_TIME", "DB_CONNECT_TIMEOUT", "DB_HEALTH_CHECK_PERIOD",
	} {
		t.Setenv(key, "")
		os.Unsetenv(key)
	}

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
	t.Setenv("APP_ENV", "production")
	t.Setenv("HTTP_ADDR", ":9090")
	t.Setenv("LOG_LEVEL", "warn")
	t.Setenv("DATABASE_URL", "postgres://test@localhost/orbit")
	t.Setenv("PUBLIC_APP_URL", "https://orbit.example.com")
	t.Setenv("DB_MAX_CONNS", "30")
	t.Setenv("DB_MIN_CONNS", "5")
	t.Setenv("DB_CONNECT_TIMEOUT", "10s")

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
	t.Setenv("APP_ENV", "staging")

	_, err := Load()
	if err == nil {
		t.Fatal("Load() should return error for invalid APP_ENV")
	}
}

func TestLoad_InvalidLogLevel(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	t.Setenv("LOG_LEVEL", "verbose")

	_, err := Load()
	if err == nil {
		t.Fatal("Load() should return error for invalid LOG_LEVEL")
	}
}

func TestLoad_ProductionRequiresDB(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("DATABASE_URL", "")

	_, err := Load()
	if err == nil {
		t.Fatal("Load() should return error when DATABASE_URL is empty in production")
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
