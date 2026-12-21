package postgres

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgproto3"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestAcquireTimeoutWithExhaustedPool(t *testing.T) {
	const (
		poolSize       = 1
		acquireTimeout = 50 * time.Millisecond
		queryDuration  = 2 * acquireTimeout
		testTimeout    = 5 * time.Second
	)
	ctx, cancel := context.WithTimeout(t.Context(), testTimeout)
	defer cancel()

	cfg, err := pgxpool.ParseConfig("postgres://test@localhost/test?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxConns = poolSize
	cfg.ConnConfig.Tracer = acquireTimeoutTracer{timeout: acquireTimeout}
	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	cfg.ConnConfig.DialFunc = func(context.Context, string, string) (net.Conn, error) {
		client, server := net.Pipe()
		go func() {
			defer server.Close()
			backend := pgproto3.NewBackend(server, server)
			if _, err := backend.ReceiveStartupMessage(); err != nil {
				return
			}
			backend.Send(&pgproto3.AuthenticationOk{})
			backend.Send(&pgproto3.ReadyForQuery{TxStatus: 'I'})
			if err := backend.Flush(); err != nil {
				return
			}
			for {
				message, err := backend.Receive()
				if err != nil {
					return
				}
				if _, ok := message.(*pgproto3.Query); !ok {
					return
				}
				time.Sleep(queryDuration)
				backend.Send(&pgproto3.CommandComplete{CommandTag: []byte("SELECT 1")})
				backend.Send(&pgproto3.ReadyForQuery{TxStatus: 'I'})
				if err := backend.Flush(); err != nil {
					return
				}
			}
		}()
		return client, nil
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	loggingPool := NewLoggingPool(pool)

	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	_, err = loggingPool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	conn.Release()
	if !errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil {
		t.Fatalf("waiting for exhausted pool returned %v, request context error %v", err, ctx.Err())
	}

	if _, err := loggingPool.Exec(ctx, "SELECT 1"); err != nil {
		t.Fatalf("query longer than acquire timeout failed: %v", err)
	}
}

func TestConfigurePoolTimeouts(t *testing.T) {
	cfg, err := pgxpool.ParseConfig("postgres://test@localhost/test?sslmode=disable&statement_timeout=0&lock_timeout=0&default_transaction_read_only=on&pool_max_conns=4")
	if err != nil {
		t.Fatal(err)
	}
	ConfigurePoolTimeouts(cfg)
	for name, want := range map[string]string{
		"statement_timeout":             "3s",
		"lock_timeout":                  "1s",
		"default_transaction_read_only": "on",
	} {
		if got := cfg.ConnConfig.RuntimeParams[name]; got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	if cfg.MaxConns != 4 {
		t.Errorf("MaxConns = %d, want 4", cfg.MaxConns)
	}
	tracer, ok := cfg.ConnConfig.Tracer.(acquireTimeoutTracer)
	if !ok || tracer.timeout != 500*time.Millisecond {
		t.Fatalf("acquire tracer = %#v, want 500 ms", cfg.ConnConfig.Tracer)
	}
}
