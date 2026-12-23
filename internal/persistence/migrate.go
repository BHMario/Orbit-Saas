package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
)

// Migrator executes versioned SQL migrations against PostgreSQL using goose.
type Migrator struct {
	sqlDB    *sql.DB
	provider *goose.Provider
}

// NewMigrator builds a Migrator backed by the given pgxpool and migration filesystem.
// It enables a PostgreSQL session advisory lock so concurrent migration invocations
// serialize safely. Callers must invoke Close() when finished to release the
// database/sql wrapper; closing the Migrator does not close the underlying pgxpool.Pool.
func NewMigrator(pool *pgxpool.Pool, fsys fs.FS) (*Migrator, error) {
	if pool == nil {
		return nil, errors.New("database pool is required for migrations")
	}
	if fsys == nil {
		return nil, errors.New("migrations filesystem is required")
	}

	sessionLocker, err := lock.NewPostgresSessionLocker(lock.WithLockTimeout(1, 60))
	if err != nil {
		return nil, fmt.Errorf("initialize migration session locker: %w", err)
	}

	sqlDB := stdlib.OpenDBFromPool(pool)
	provider, err := goose.NewProvider(
		goose.DialectPostgres,
		sqlDB,
		fsys,
		goose.WithSessionLocker(sessionLocker),
	)
	if err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("initialize migration provider: %w", err)
	}

	return &Migrator{
		sqlDB:    sqlDB,
		provider: provider,
	}, nil
}

// Up applies all pending migrations.
func (m *Migrator) Up(ctx context.Context) ([]*goose.MigrationResult, error) {
	results, err := m.provider.Up(ctx)
	if err != nil {
		return nil, fmt.Errorf("apply migrations: %w", err)
	}
	return results, nil
}

// Down reverts the most recently applied migration.
func (m *Migrator) Down(ctx context.Context) (*goose.MigrationResult, error) {
	result, err := m.provider.Down(ctx)
	if err != nil {
		return nil, fmt.Errorf("revert last migration: %w", err)
	}
	return result, nil
}

// DownTo reverts migrations down to the target version (0 reverts all migrations).
func (m *Migrator) DownTo(ctx context.Context, version int64) ([]*goose.MigrationResult, error) {
	results, err := m.provider.DownTo(ctx, version)
	if err != nil {
		return nil, fmt.Errorf("revert migrations to version %d: %w", version, err)
	}
	return results, nil
}

// Status returns the applied/pending status of all known migrations.
func (m *Migrator) Status(ctx context.Context) ([]*goose.MigrationStatus, error) {
	statuses, err := m.provider.Status(ctx)
	if err != nil {
		return nil, fmt.Errorf("read migration status: %w", err)
	}
	return statuses, nil
}

// Version returns the current applied migration version in the database.
func (m *Migrator) Version(ctx context.Context) (int64, error) {
	version, err := m.provider.GetDBVersion(ctx)
	if err != nil {
		return 0, fmt.Errorf("read migration version: %w", err)
	}
	return version, nil
}

// Close closes the underlying database/sql handle without closing the pgxpool.Pool.
func (m *Migrator) Close() error {
	if m.sqlDB == nil {
		return nil
	}
	return m.sqlDB.Close()
}
