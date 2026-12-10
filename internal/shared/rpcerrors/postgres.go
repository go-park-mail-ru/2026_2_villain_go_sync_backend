package rpcerrors

import (
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

const (
	sqlStateQueryCanceled    = "57014"
	sqlStateLockNotAvailable = "55P03"
)

func IsPostgresTimeout(err error) bool {
	var pgErr *pgconn.PgError

	if !errors.As(err, &pgErr) {
		return false
	}

	return pgErr.Code == sqlStateQueryCanceled ||
		pgErr.Code == sqlStateLockNotAvailable
}
