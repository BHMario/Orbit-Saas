package config

import (
	"os"
	"testing"
)

func TestLoad_Defaults(t *testing.T) {
	// Clear env vars that might interfere
	for _, key := range []string{"APP_ENV", "HTTP_ADDR", "LOG_LEVEL", "DATABASE_URL"} {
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
}

func TestLoad_CustomValues(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("HTTP_ADDR", ":9090")
	t.Setenv("LOG_LEVEL", "warn")
	t.Setenv("DATABASE_URL", "postgres://test@localhost/orbit")
	t.Setenv("PUBLIC_APP_URL", "https://orbit.example.com")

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
