package persistence

import (
	"context"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func TestNewPool_EmptyURL(t *testing.T) {
	pool, err := NewPool(context.Background(), PoolConfig{})
	if err == nil {
		pool.Close()
		t.Fatal("expected error for empty URL, got nil")
	}
	if !strings.Contains(err.Error(), "database URL is required") {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestNewPool_InvalidURLDoesNotLeakCredentials(t *testing.T) {
	secret := "super-secret-password-123"
	pool, err := NewPool(context.Background(), PoolConfig{
		URL: "postgres://orbit:" + secret + "@[::1:5432/orbit",
	})
	if err == nil {
		pool.Close()
		t.Fatal("expected error for invalid URL, got nil")
	}
	if strings.Contains(err.Error(), secret) {
		t.Errorf("error message leaked password: %v", err)
	}
}

func TestNewPool_UnreachableHostReturnsClearError(t *testing.T) {
	secret := "super-secret-password-456"
	pool, err := NewPool(context.Background(), PoolConfig{
		URL:            "postgres://orbit:" + secret + "@127.0.0.1:1/orbit?sslmode=disable",
		ConnectTimeout: 300 * time.Millisecond,
	})
	if err == nil {
		pool.Close()
		t.Fatal("expected error for unreachable PostgreSQL host, got nil")
	}
	if strings.Contains(err.Error(), secret) {
		t.Errorf("error message leaked password: %v", err)
	}
	if !strings.Contains(err.Error(), "connect to PostgreSQL") {
		t.Errorf("expected clear context in error, got: %v", err)
	}
}

func TestCheckHealth_NilPool(t *testing.T) {
	if err := CheckHealth(context.Background(), nil); err == nil {
		t.Fatal("expected error for nil pool, got nil")
	}
}

func TestNewMigrator_Validation(t *testing.T) {
	memFS := fstest.MapFS{
		"00001_test.sql": {Data: []byte("-- +goose Up\nSELECT 1;\n")},
	}

	if _, err := NewMigrator(nil, memFS); err == nil {
		t.Fatal("expected error for nil pool, got nil")
	}
}
