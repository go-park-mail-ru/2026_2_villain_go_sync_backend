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

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"
	pb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/seeker/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/config"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/metrics"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/repository/postgres"
	profiledelivery "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/seeker/delivery/profile"
	resumedelivery "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/seeker/delivery/resume"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/seeker/pdf"
	profilerepo "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/seeker/repository/profile"
	resumerepo "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/seeker/repository/resume"
	profileusecase "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/seeker/usecase/profile"
	resumeusecase "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/seeker/usecase/resume"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/profileimage"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/s3"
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
	cfg, err := config.LoadSeeker()
	if err != nil {
		return fmt.Errorf("load seeker config: %w", err)
	}
	s3cfg, err := config.LoadS3()
	if err != nil {
		return fmt.Errorf("load s3 config: %w", err)
	}

	startup, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	pool, err := postgres.NewPostgresPool(startup, cfg.DSN())
	if err != nil {
		return fmt.Errorf("connect db: %w", err)
	}
	defer pool.Close()
	sdkConfig, err := awsconfig.LoadDefaultConfig(startup,
		awsconfig.WithRegion(s3cfg.Region),
		awsconfig.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(s3cfg.AccessKey, s3cfg.SecretKey, "")),
	)
	if err != nil {
		return fmt.Errorf("configure s3: %w", err)
	}
	client := awss3.NewFromConfig(sdkConfig, func(o *awss3.Options) {
		o.BaseEndpoint = aws.String(s3cfg.Endpoint)
		o.UsePathStyle = true
	})
	storage := s3.NewLoggingAdapter(s3.NewAdapter(client, s3cfg.Bucket))
	loggingPool := postgres.NewLoggingPool(pool)
	profiles := profileusecase.NewProfileUsecase(profilerepo.NewPostgresRepository(loggingPool), storage)
	pdfGenerator, err := pdf.NewGenerator()
	if err != nil {
		return fmt.Errorf("initialize resume PDF generator: %w", err)
	}
	resumes := resumeusecase.NewResumeUsecase(resumerepo.NewPostgresRepository(loggingPool), pdfGenerator)

	listener, err := net.Listen("tcp", fmt.Sprintf(":%d", cfg.GRPCPort))
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	defer listener.Close()

	grpcMetrics := metrics.NewGRPCMetrics()
	server := grpc.NewServer(
		grpc.MaxRecvMsgSize(profileimage.MaxRPCMessageSize),
		grpc.UnaryInterceptor(grpcMetrics.UnaryInterceptor),
	)
	healthpb.RegisterHealthServer(server, health.NewServer())
	pb.RegisterSeekerServiceServer(server, profiledelivery.NewHandler(profiles))
	pb.RegisterResumeServiceServer(server, resumedelivery.NewHandler(resumes))

	metricsListener, err := net.Listen("tcp", ":9103")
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
	log.Printf("Seeker and Resume gRPC services listening on %s", listener.Addr())
	if err := server.Serve(listener); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
		return fmt.Errorf("serve gRPC: %w", err)
	}
	return nil
}
