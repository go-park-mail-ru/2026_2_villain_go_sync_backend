package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	authv1 "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/auth/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/config"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/metrics"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/repository/postgres"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/auth/delivery"
	repository "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/auth/repository"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/auth/security"
	usecase "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/auth/usecase"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := run(ctx); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context) error {
	cfg, err := config.LoadAuth()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	tokens, err := security.NewTokenManager(cfg.JWTPrivateKey, cfg.AccessTokenTTL, cfg.RefreshTokenTTL)
	if err != nil {
		return fmt.Errorf("configure token manager: %w", err)
	}

	connectCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	pool, err := postgres.NewPostgresPool(connectCtx, cfg.DSN())
	cancel()
	if err != nil {
		return fmt.Errorf("connect db: %w", err)
	}
	defer pool.Close()

	listener, err := net.Listen("tcp", ":50051")
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	defer listener.Close()

	users := repository.NewPostgresRepository(pool)
	handler := delivery.NewAuthGRPCHandler(usecase.NewAuthUsecase(users, tokens))
	grpcMetrics := metrics.NewGRPCMetrics()
	server := grpc.NewServer(
		grpc.UnaryInterceptor(grpcMetrics.UnaryInterceptor),
	)
	healthpb.RegisterHealthServer(server, health.NewServer())
	authv1.RegisterAuthServiceServer(server, handler)

	log.Printf("Auth gRPC server listening on %s", listener.Addr())

	metricsListener, err := net.Listen("tcp", ":9101")
	if err != nil {
		return fmt.Errorf("listen metrics: %w", err)
	}

	mux := http.NewServeMux()
	mux.Handle("GET /metrics", grpcMetrics.Handler())

	metricsServer := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		if err := metricsServer.Serve(metricsListener); err != nil &&
			!errors.Is(err, http.ErrServerClosed) {
			log.Printf("serve metrics: %v", err)
		}
	}()

	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := metricsServer.Shutdown(shutdownCtx); err != nil {
			log.Printf("shutdown metrics: %v", err)
		}
	}()

	return serve(ctx, server, listener)
}

func serve(ctx context.Context, server *grpc.Server, listener net.Listener) error {
	result := make(chan error, 1)
	go func() {
		result <- server.Serve(listener)
	}()

	select {
	case err := <-result:
		if err != nil {
			return fmt.Errorf("serve gRPC: %w", err)
		}
		return nil
	case <-ctx.Done():
	}

	stopped := make(chan struct{})
	go func() {
		server.GracefulStop()
		close(stopped)
	}()

	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	select {
	case <-stopped:
	case <-timer.C:
		server.Stop()
	}

	if err := <-result; err != nil && !errors.Is(err, grpc.ErrServerStopped) {
		return fmt.Errorf("serve gRPC: %w", err)
	}
	return nil
}
