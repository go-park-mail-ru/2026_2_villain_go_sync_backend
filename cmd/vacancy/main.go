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

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"
	vacancyv1 "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/vacancy/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/config"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/metrics"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/repository/postgres"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/runtimeconfigclient"
	user "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/auth/repository"
	companydelivery "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/vacancy/delivery/company"
	vacancydelivery "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/vacancy/delivery/vacancy"
	companyrepo "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/vacancy/repository/company"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/vacancy/repository/vacancy"
	companyusecase "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/vacancy/usecase/company"
	vacancyusecase "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/vacancy/usecase/vacancy"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/profileimage"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/s3"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"
)

const dbAcquireTimeout = 500 * time.Millisecond

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context) error {
	cfg, err := config.LoadVacancy()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	s3Config, err := config.LoadS3()
	if err != nil {
		return fmt.Errorf("load s3 config: %w", err)
	}
	startup, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	pool, err := postgres.NewPostgresPoolWithAcquireTimeout(
		startup,
		cfg.DSN(),
		dbAcquireTimeout,
	)
	if err != nil {
		return fmt.Errorf("connect db: %w", err)
	}
	defer pool.Close()
	loggingPool := postgres.NewLoggingPool(pool)

	settings, stopSettings, err := runtimeconfigclient.Start(ctx, os.Getenv("ONLINECONF_URL"), os.Getenv("ONLINECONF_SNAPSHOT_SECRET"))
	if err != nil {
		return fmt.Errorf("configure OnlineConf: %w", err)
	}
	defer stopSettings()

	vacancyRepo := vacancy.NewPostgresRepository(loggingPool)
	userRepo := user.NewPostgresRepository(loggingPool)
	usecase := vacancyusecase.NewVacancyUsecase(vacancyRepo, userRepo, settings)
	vacancyHandler := vacancydelivery.NewHandler(usecase)

	sdkConfig, err := awsconfig.LoadDefaultConfig(startup,
		awsconfig.WithRegion(s3Config.Region),
		awsconfig.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(s3Config.AccessKey, s3Config.SecretKey, "")),
	)
	if err != nil {
		return fmt.Errorf("load s3 SDK config: %w", err)
	}
	s3Client := awss3.NewFromConfig(sdkConfig, func(options *awss3.Options) {
		options.BaseEndpoint = aws.String(s3Config.Endpoint)
		options.UsePathStyle = true
	})
	storage := s3.NewAdapter(s3Client, s3Config.Bucket)
	companies := companyrepo.NewPostgresRepository(loggingPool)
	companyHandler := companydelivery.NewHandler(companyusecase.NewCompanyUsecase(companies, storage))

	listener, err := net.Listen("tcp", fmt.Sprintf(":%d", cfg.GRPCPort))
	if err != nil {
		return fmt.Errorf("net listen: %w", err)
	}
	defer listener.Close()
	grpcMetrics := metrics.NewGRPCMetrics()
	server := grpc.NewServer(
		grpc.MaxRecvMsgSize(profileimage.MaxRPCMessageSize),
		grpc.UnaryInterceptor(grpcMetrics.UnaryInterceptor),
	)
	healthpb.RegisterHealthServer(server, health.NewServer())
	vacancyv1.RegisterVacancyServiceServer(server, vacancyHandler)
	vacancyv1.RegisterCompanyServiceServer(server, companyHandler)
	reflection.Register(server)

	metricsListener, err := net.Listen("tcp", ":9102")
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
	log.Printf("vacancy gRPC server listening on %s", listener.Addr())
	if err := server.Serve(listener); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
		return fmt.Errorf("serve grpc: %w", err)
	}
	return nil
}
