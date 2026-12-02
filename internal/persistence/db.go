// Package persistence manages PostgreSQL connection pooling and SQL migrations.
package persistence

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	defaultMaxConns          int32 = 20
	defaultMinConns          int32 = 2
	defaultMaxConnLifetime         = 30 * time.Minute
	defaultMaxConnIdleTime         = 5 * time.Minute
	defaultConnectTimeout          = 5 * time.Second
	defaultHealthCheckPeriod       = 1 * time.Minute
	defaultPingTimeout             = 2 * time.Second
)

// PoolConfig configures a PostgreSQL pgxpool connection pool.
type PoolConfig struct {
	URL               string
	MaxConns          int32
	MinConns          int32
	MaxConnLifetime   time.Duration
	MaxConnIdleTime   time.Duration
	ConnectTimeout    time.Duration
	HealthCheckPeriod time.Duration
}

// NewPool creates, configures, and verifies a PostgreSQL connection pool.
// If parsing fails or the database cannot be reached within ConnectTimeout,
// any created resources are closed and a sanitized, clear error is returned.
func NewPool(ctx context.Context, cfg PoolConfig) (*pgxpool.Pool, error) {
	if cfg.URL == "" {
		return nil, errors.New("database URL is required")
	}

	applyPoolDefaults(&cfg)

	poolCfg, err := pgxpool.ParseConfig(cfg.URL)
	if err != nil {
		// Avoid echoing raw connection strings which may contain credentials.
		return nil, fmt.Errorf("invalid database URL format: %w", err)
	}

	poolCfg.MaxConns = cfg.MaxConns
	poolCfg.MinConns = cfg.MinConns
	poolCfg.MaxConnLifetime = cfg.MaxConnLifetime
	poolCfg.MaxConnIdleTime = cfg.MaxConnIdleTime
	poolCfg.HealthCheckPeriod = cfg.HealthCheckPeriod
	poolCfg.PingTimeout = defaultPingTimeout
	poolCfg.ConnConfig.ConnectTimeout = cfg.ConnectTimeout

	connectCtx, cancel := context.WithTimeout(ctx, cfg.ConnectTimeout)
	defer cancel()

	pool, err := pgxpool.NewWithConfig(connectCtx, poolCfg)
	if err != nil {
		return nil, fmt.Errorf(
			"create PostgreSQL pool (%s:%d/%s): %w",
			poolCfg.ConnConfig.Host,
			poolCfg.ConnConfig.Port,
			poolCfg.ConnConfig.Database,
			err,
		)
	}

	if err := pool.Ping(connectCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf(
			"connect to PostgreSQL (%s:%d/%s): %w",
			poolCfg.ConnConfig.Host,
			poolCfg.ConnConfig.Port,
			poolCfg.ConnConfig.Database,
			err,
		)
	}

	return pool, nil
}

// CheckHealth verifies that the PostgreSQL pool can respond to a ping within a bounded timeout.
func CheckHealth(ctx context.Context, pool *pgxpool.Pool) error {
	if pool == nil {
		return errors.New("database pool is not initialized")
	}

	pingCtx, cancel := context.WithTimeout(ctx, defaultPingTimeout)
	defer cancel()

	if err := pool.Ping(pingCtx); err != nil {
		return fmt.Errorf("database ping failed: %w", err)
	}
	return nil
}

func applyPoolDefaults(cfg *PoolConfig) {
	if cfg.MaxConns <= 0 {
		cfg.MaxConns = defaultMaxConns
	}
	if cfg.MinConns < 0 {
		cfg.MinConns = defaultMinConns
	}
	if cfg.MinConns > cfg.MaxConns {
		cfg.MinConns = cfg.MaxConns
	}
	if cfg.MaxConnLifetime <= 0 {
		cfg.MaxConnLifetime = defaultMaxConnLifetime
	}
	if cfg.MaxConnIdleTime <= 0 {
		cfg.MaxConnIdleTime = defaultMaxConnIdleTime
	}
	if cfg.ConnectTimeout <= 0 {
		cfg.ConnectTimeout = defaultConnectTimeout
	}
	if cfg.HealthCheckPeriod <= 0 {
		cfg.HealthCheckPeriod = defaultHealthCheckPeriod
	}
}
