package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	applicationpb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/application/v1"
	notificationpb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/notification/v1"
	seekerpb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/seeker/v1"
	vacancypb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/vacancy/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/config"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/metrics"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/repository/postgres"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/runtimeconfigclient"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/application/clients"
	grpcdelivery "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/application/delivery"
	apprepo "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/application/repository"
	usecase "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/application/usecase"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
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
	cfg, err := config.LoadApplication()
	if err != nil {
		return fmt.Errorf("load application config: %w", err)
	}
	startup, cancel := context.WithTimeout(ctx, 5*time.Second)
	pool, err := postgres.NewPostgresPool(startup, cfg.DSN())
	cancel()
	if err != nil {
		return fmt.Errorf("connect db: %w", err)
	}
	defer pool.Close()

	seeker, err := grpc.NewClient(cfg.SeekerGRPCAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("configure seeker client: %w", err)
	}
	defer seeker.Close()
	vacancy, err := grpc.NewClient(cfg.VacancyGRPCAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("configure vacancy client: %w", err)
	}
	defer vacancy.Close()

	settings, stopSettings, err := runtimeconfigclient.Start(ctx, os.Getenv("ONLINECONF_URL"), os.Getenv("ONLINECONF_SNAPSHOT_SECRET"))
	if err != nil {
		return fmt.Errorf("configure OnlineConf: %w", err)
	}
	defer stopSettings()

	repo := apprepo.NewPostgresRepository(postgres.NewLoggingPool(pool))
	application := usecase.NewApplicationUsecase(repo,
		clients.Resumes{Client: seekerpb.NewResumeServiceClient(seeker)},
		clients.Vacancies{Client: vacancypb.NewVacancyServiceClient(vacancy)},
		repo, settings,
	)
	listener, err := net.Listen("tcp", fmt.Sprintf(":%d", cfg.GRPCPort))
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	defer listener.Close()
	grpcMetrics := metrics.NewGRPCMetrics()
	server := grpc.NewServer(
		grpc.UnaryInterceptor(grpcMetrics.UnaryInterceptor),
	)
	healthpb.RegisterHealthServer(server, health.NewServer())
	grpcdelivery.Register(server, application)
	applicationpb.RegisterApplicationViewServiceServer(server, &grpcdelivery.ViewServer{Views: &usecase.Views{Repo: repo}})
	notification, err := grpc.NewClient(cfg.NotificationGRPCAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("configure notification client: %w", err)
	}
	defer notification.Close()
	dispatcher := usecase.Dispatcher{Queue: repo, Publisher: clients.Notifications{Client: notificationpb.NewNotificationServiceClient(notification)}}
	workerCtx, stopWorker := context.WithCancel(ctx)
	defer stopWorker()
	go dispatcher.Run(workerCtx)

	metricsListener, err := net.Listen("tcp", ":9104")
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
	log.Printf("Application gRPC service listening on %s", listener.Addr())
	if err := server.Serve(listener); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
		return fmt.Errorf("serve gRPC: %w", err)
	}
	return nil
}
