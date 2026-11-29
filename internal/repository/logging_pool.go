package repository

import (
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/repository/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
)

type LoggingPool = postgres.LoggingPool

func NewLoggingPool(pool *pgxpool.Pool) *LoggingPool {
	return postgres.NewLoggingPool(pool)
}
