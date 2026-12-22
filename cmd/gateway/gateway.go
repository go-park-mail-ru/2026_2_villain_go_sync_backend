package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"time"

	applicationv1 "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/application/v1"
	authv1 "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/auth/v1"
	notificationv1 "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/notification/v1"
	seekerv1 "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/seeker/v1"
	vacancyv1 "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/vacancy/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/config"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/handlers/application"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/handlers/auth"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/handlers/company"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/handlers/resume"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/handlers/runtimeconfig"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/handlers/seeker"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/handlers/vacancy"
	health "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/health"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/middleware"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/security"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/server"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/requestid"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/runtimeconfigclient"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
)

type gateway struct {
	http.Handler
	connections  []*grpc.ClientConn
	stopSettings func()
}

func buildGateway(ctx context.Context, cfg *config.GatewayConfig, opts ...grpc.DialOption) (*gateway, error) {
	verifier, err := security.NewVerifier(cfg.JWTPublicKey)
	if err != nil {
		return nil, fmt.Errorf("configure access token verifier: %w", err)
	}

	opts = append([]grpc.DialOption{
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithChainUnaryInterceptor(requestOptions(cfg.GRPCTimeout)),
	}, opts...)
	result := &gateway{}
	var authConn, vacancyConn, seekerConn, applicationConn, notificationConn *grpc.ClientConn
	for _, target := range []struct {
		name, address string
		connection    **grpc.ClientConn
	}{
		{"auth", cfg.AuthGRPCAddr, &authConn},
		{"vacancy", cfg.VacancyGRPCAddr, &vacancyConn},
		{"seeker", cfg.UserGRPCAddr, &seekerConn},
		{"application", cfg.ApplicationGRPCAddr, &applicationConn},
		{"notification", cfg.NotificationGRPCAddr, &notificationConn},
	} {
		conn, err := grpc.NewClient(target.address, opts...)
		if err != nil {
			return nil, errors.Join(fmt.Errorf("configure %s gRPC client: %w", target.name, err), result.Close())
		}
		*target.connection = conn
		result.connections = append(result.connections, conn)
	}

	authHTTP := auth.NewAuthHandler(authv1.NewAuthServiceClient(authConn))
	vacancyHTTP := vacancy.NewHandler(vacancyv1.NewVacancyServiceClient(vacancyConn))
	companyHTTP := company.NewHandler(vacancyv1.NewCompanyServiceClient(vacancyConn))
	seekerHTTP := seeker.NewHandler(seekerv1.NewSeekerServiceClient(seekerConn))
	resumeHTTP := resume.NewHandler(seekerv1.NewResumeServiceClient(seekerConn))
	notifications := application.NewNotificationHandler(notificationv1.NewNotificationServiceClient(notificationConn), applicationv1.NewApplicationViewServiceClient(applicationConn))
	applicationHTTP := application.NewHandler(applicationv1.NewApplicationServiceClient(applicationConn))

	snapshotSecret := os.Getenv("ONLINECONF_SNAPSHOT_SECRET")
	settings, stopSettings, err := runtimeconfigclient.Start(ctx, cfg.OnlineConfURL, snapshotSecret)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("configure OnlineConf: %w", err), result.Close())
	}
	result.stopSettings = stopSettings
	configHTTP := runtimeconfig.NewHandler(settings)
	result.Handler = server.New(server.Handlers{
		Health:          http.HandlerFunc(health.Health),
		RuntimeConfig:   http.HandlerFunc(configHTTP.Get),
		OnlineConfAdmin: onlineConfAdmin(cfg.OnlineConfURL, snapshotSecret),
		Register:        http.HandlerFunc(authHTTP.Register),
		Login:           http.HandlerFunc(authHTTP.Login),
		Refresh:         http.HandlerFunc(authHTTP.Refresh),
		Logout:          http.HandlerFunc(authHTTP.Logout),
		Me:              http.HandlerFunc(authHTTP.Me),

		ListVacancies:         middleware.OptionalAuth(verifier, http.HandlerFunc(vacancyHTTP.ListVacancies)),
		GetVacancy:            middleware.OptionalAuth(verifier, http.HandlerFunc(vacancyHTTP.GetByID)),
		CreateVacancy:         http.HandlerFunc(vacancyHTTP.CreateVacancy),
		ListEmployerVacancies: http.HandlerFunc(vacancyHTTP.ListVacanciesByEmployer),
		UpdateVacancy:         http.HandlerFunc(vacancyHTTP.UpdateVacancy),
		DeleteVacancy:         http.HandlerFunc(vacancyHTTP.Delete),
		ListCategories:        http.HandlerFunc(vacancyHTTP.ListCategories),

		ListFavoriteVacancies: http.HandlerFunc(vacancyHTTP.ListFavorites),
		AddFavoriteVacancy:    http.HandlerFunc(vacancyHTTP.AddFavorite),
		RemoveFavoriteVacancy: http.HandlerFunc(vacancyHTTP.RemoveFavorite),
		UpsertVacancyNote:     http.HandlerFunc(vacancyHTTP.UpsertNote),
		DeleteVacancyNote:     http.HandlerFunc(vacancyHTTP.DeleteNote),

		CreateResume: http.HandlerFunc(resumeHTTP.Create),
		UpdateResume: http.HandlerFunc(resumeHTTP.Update),
		DeleteResume: http.HandlerFunc(resumeHTTP.Delete),
		GetResume:    http.HandlerFunc(resumeHTTP.GetByID),
		ListResumes:  http.HandlerFunc(resumeHTTP.ListBySeekerID),
		DownloadPDF:  http.HandlerFunc(resumeHTTP.DownloadPDF),

		GetSeeker:          http.HandlerFunc(seekerHTTP.GetSeekerByID),
		GetSeekerAvatar:    http.HandlerFunc(seekerHTTP.GetSeekerAvatar),
		UpdateSeeker:       http.HandlerFunc(seekerHTTP.UpdateSeeker),
		UploadSeekerAvatar: http.HandlerFunc(seekerHTTP.UploadSeekerAvatar),
		DeleteSeekerAvatar: http.HandlerFunc(seekerHTTP.DeleteSeekerAvatar),

		GetEmployer:        http.HandlerFunc(companyHTTP.GetPublicEmployer),
		GetEmployerLogo:    http.HandlerFunc(companyHTTP.GetEmployerLogo),
		UpdateEmployer:     http.HandlerFunc(companyHTTP.UpdateEmployer),
		UploadEmployerLogo: http.HandlerFunc(companyHTTP.UploadEmployerLogo),
		DeleteEmployerLogo: http.HandlerFunc(companyHTTP.DeleteEmployerLogo),

		ListNotifications:       http.HandlerFunc(notifications.List),
		UnreadCount:             http.HandlerFunc(notifications.UnreadCount),
		NotificationStream:      http.HandlerFunc(notifications.Stream),
		DismissNotification:     http.HandlerFunc(notifications.Dismiss),
		MarkNotificationRead:    http.HandlerFunc(notifications.MarkRead),
		MarkNotificationsRead:   http.HandlerFunc(notifications.MarkAllRead),
		Indicators:              http.HandlerFunc(notifications.Indicators),
		MarkApplicationSeen:     http.HandlerFunc(notifications.MarkApplicationSeen),
		CreateApplication:       http.HandlerFunc(applicationHTTP.Create),
		UpdateApplicationStatus: http.HandlerFunc(applicationHTTP.UpdateStatus),
		ListMyApplications:      http.HandlerFunc(applicationHTTP.ListMine),
		ListEmployerApplicants:  http.HandlerFunc(applicationHTTP.ListEmployerApplicants),
		ListVacancyApplicants:   http.HandlerFunc(applicationHTTP.ListVacancyApplicants),
	}, func(next http.Handler) http.Handler {
		return middleware.Auth(verifier, next)
	})
	return result, nil
}

func (g *gateway) Close() error {
	if g.stopSettings != nil {
		g.stopSettings()
	}
	var err error
	for _, conn := range g.connections {
		err = errors.Join(err, conn.Close())
	}
	return err
}

func requestOptions(timeout time.Duration) grpc.UnaryClientInterceptor {
	return func(ctx context.Context, method string, req, reply any, conn *grpc.ClientConn, invoke grpc.UnaryInvoker, opts ...grpc.CallOption) error {
		ctx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		if id := requestid.FromContext(ctx); id != "" {
			md, _ := metadata.FromOutgoingContext(ctx)
			if md == nil {
				md = metadata.MD{}
			}
			md.Set("x-request-id", id)
			ctx = metadata.NewOutgoingContext(ctx, md)
		}
		return invoke(ctx, method, req, reply, conn, opts...)
	}
}
