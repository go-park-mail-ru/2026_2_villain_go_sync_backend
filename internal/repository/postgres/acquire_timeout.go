package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type acquireCancelKey struct{}

type acquireTimeoutTracer struct {
	timeout time.Duration
}

func (t acquireTimeoutTracer) TraceAcquireStart(
	ctx context.Context,
	_ *pgxpool.Pool,
	_ pgxpool.TraceAcquireStartData,
) context.Context {
	ctx, cancel := context.WithTimeout(ctx, t.timeout)
	return context.WithValue(ctx, acquireCancelKey{}, cancel)
}

func (t acquireTimeoutTracer) TraceAcquireEnd(
	ctx context.Context,
	_ *pgxpool.Pool,
	_ pgxpool.TraceAcquireEndData,
) {
	if cancel, ok := ctx.Value(acquireCancelKey{}).(context.CancelFunc); ok {
		cancel()
	}
}

func (t acquireTimeoutTracer) TraceQueryStart(
	ctx context.Context,
	_ *pgx.Conn,
	_ pgx.TraceQueryStartData,
) context.Context {
	return ctx
}

func (t acquireTimeoutTracer) TraceQueryEnd(
	context.Context,
	*pgx.Conn,
	pgx.TraceQueryEndData,
) {
}
