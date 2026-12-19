package persistence

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/BHMario/orbit/db/migrations"
	"github.com/BHMario/orbit/internal/persistence/sqlcdb"
)

func TestMigrations_FromEmptyDBAndPoolClose(t *testing.T) {
	testURL := os.Getenv("DATABASE_TEST_URL")
	if testURL == "" {
		t.Skip("DATABASE_TEST_URL not set; skipping PostgreSQL integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := NewPool(ctx, PoolConfig{
		URL:            testURL,
		MaxConns:       4,
		MinConns:       1,
		ConnectTimeout: 5 * time.Second,
	})
	if err != nil {
		t.Fatalf("NewPool() failed: %v", err)
	}

	if err := CheckHealth(ctx, pool); err != nil {
		pool.Close()
		t.Fatalf("CheckHealth() failed: %v", err)
	}

	migrator, err := NewMigrator(pool, migrations.FS)
	if err != nil {
		pool.Close()
		t.Fatalf("NewMigrator() failed: %v", err)
	}
	defer func() {
		if err := migrator.Close(); err != nil {
			t.Errorf("migrator.Close() failed: %v", err)
		}
	}()

	// Ensure clean starting state (empty DB schema version 0).
	if _, err := migrator.DownTo(ctx, 0); err != nil {
		pool.Close()
		t.Fatalf("DownTo(0) failed: %v", err)
	}

	ver, err := migrator.Version(ctx)
	if err != nil {
		pool.Close()
		t.Fatalf("Version() failed: %v", err)
	}
	if ver != 0 {
		pool.Close()
		t.Fatalf("expected version 0 after reset, got %d", ver)
	}

	// Apply all migrations from empty DB.
	results, err := migrator.Up(ctx)
	if err != nil {
		pool.Close()
		t.Fatalf("Up() failed: %v", err)
	}
	if len(results) == 0 {
		pool.Close()
		t.Fatal("expected at least 1 migration applied from empty DB")
	}

	ver, err = migrator.Version(ctx)
	if err != nil {
		pool.Close()
		t.Fatalf("Version() after Up failed: %v", err)
	}
	expectedTopVersion := int64(len(results))
	if ver != expectedTopVersion {
		pool.Close()
		t.Fatalf("expected version %d after Up, got %d", expectedTopVersion, ver)
	}

	// Verify citext extension was created.
	var extName string
	if err := pool.QueryRow(ctx, "SELECT extname FROM pg_extension WHERE extname = 'citext'").Scan(&extName); err != nil {
		pool.Close()
		t.Fatalf("expected citext extension to exist: %v", err)
	}

	// Verify Status reports applied.
	statuses, err := migrator.Status(ctx)
	if err != nil {
		pool.Close()
		t.Fatalf("Status() failed: %v", err)
	}
	if len(statuses) == 0 {
		pool.Close()
		t.Fatal("expected non-empty migration status")
	}

	// Verify Up is idempotent when already at latest version.
	secondRun, err := migrator.Up(ctx)
	if err != nil {
		pool.Close()
		t.Fatalf("second Up() failed: %v", err)
	}
	if len(secondRun) != 0 {
		pool.Close()
		t.Errorf("expected 0 migrations on second Up(), got %d", len(secondRun))
	}

	// Verify Down reverts the latest migration cleanly.
	downRes, err := migrator.Down(ctx)
	if err != nil {
		pool.Close()
		t.Fatalf("Down() failed: %v", err)
	}
	if downRes == nil {
		pool.Close()
		t.Fatal("expected non-nil Down() result")
	}

	ver, err = migrator.Version(ctx)
	if err != nil {
		pool.Close()
		t.Fatalf("Version() after Down failed: %v", err)
	}
	if ver != expectedTopVersion-1 {
		pool.Close()
		t.Fatalf("expected version %d after Down, got %d", expectedTopVersion-1, ver)
	}

	// Leave test DB migrated cleanly.
	if _, err := migrator.Up(ctx); err != nil {
		pool.Close()
		t.Fatalf("final Up() failed: %v", err)
	}

	// Verify sqlc generated query and explicit transaction wrapper work against PostgreSQL.
	if err := WithTxQueries(ctx, pool, func(q *sqlcdb.Queries, _ pgx.Tx) error {
		ok, err := q.CheckDatabaseReadiness(ctx)
		if err != nil {
			return err
		}
		if ok != 1 {
			t.Fatalf("expected ok=1, got %d", ok)
		}
		return nil
	}); err != nil {
		pool.Close()
		t.Fatalf("WithTxQueries() failed: %v", err)
	}

	// Verify pool closes cleanly and rejects subsequent pings.
	pool.Close()
	if err := CheckHealth(ctx, pool); err == nil {
		t.Fatal("expected CheckHealth() to fail after pool.Close()")
	}
}
