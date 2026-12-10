package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	acquireTimeoutDefault = 500 * time.Millisecond
	maxConns              = 10
	minConns              = 2
	maxConnLifetime       = time.Hour
	maxConnIdleTime       = 5 * time.Minute
)

func NewPostgresPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	return NewPostgresPoolWithAcquireTimeout(ctx, dsn, acquireTimeoutDefault)
}

func NewPostgresPoolWithAcquireTimeout(
	ctx context.Context,
	dsn string,
	acquireTimeout time.Duration,
) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse dsn: %w", err)
	}

	cfg.MaxConns = maxConns
	cfg.MinConns = minConns
	cfg.MaxConnLifetime = maxConnLifetime
	cfg.MaxConnIdleTime = maxConnIdleTime

	if acquireTimeout > 0 {
		cfg.ConnConfig.Tracer = acquireTimeoutTracer{
			timeout: acquireTimeout,
		}
	}

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("create pool: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping: %w", err)
	}

	return pool, nil
}
