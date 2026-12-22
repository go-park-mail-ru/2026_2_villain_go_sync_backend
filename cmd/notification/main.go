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

	notificationpb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/notification/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/config"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/metrics"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/repository/postgres"
	grpcdelivery "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/notification/delivery"
	notifrepo "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/notification/repository"
	usecase "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/notification/usecase"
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
	cfg, err := config.LoadNotification()
	if err != nil {
		return fmt.Errorf("load notification config: %w", err)
	}
	startup, cancel := context.WithTimeout(ctx, 5*time.Second)
	pool, err := postgres.NewPostgresPool(startup, cfg.DSN())
	cancel()
	if err != nil {
		return fmt.Errorf("connect db: %w", err)
	}
	defer pool.Close()

	repo := notifrepo.NewPostgresRepository(postgres.NewLoggingPool(pool))
	listener, err := net.Listen("tcp", fmt.Sprintf(":%d", cfg.GRPCPort))
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	defer listener.Close()
	grpcMetrics := metrics.NewGRPCMetrics()
	server := grpc.NewServer(
		grpc.UnaryInterceptor(grpcMetrics.UnaryInterceptor), grpc.StreamInterceptor(grpcMetrics.StreamInterceptor),
	)
	healthpb.RegisterHealthServer(server, health.NewServer())

	notifications := notifrepo.NewNotificationListener()
	go notifications.Run(ctx, cfg.DSN())
	notificationpb.RegisterNotificationServiceServer(server, grpcdelivery.NewNotificationServer(usecase.NewNotificationUsecase(repo, notifications)))

	metricsListener, err := net.Listen("tcp", ":9105")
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

	stop := context.AfterFunc(ctx, func() {
		force := time.AfterFunc(5*time.Second, server.Stop)
		defer force.Stop()
		server.GracefulStop()
	})
	defer stop()
	log.Printf("Notification gRPC service listening on %s", listener.Addr())
	if err := server.Serve(listener); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
		return fmt.Errorf("serve gRPC: %w", err)
	}
	return nil
}
