package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	apppb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/application/v1"
	authpb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/auth/v1"
	seekerpb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/seeker/v1"
	vacancypb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/vacancy/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/config"
	tokens "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/auth/security"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/profileimage"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/rpcidentity"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/connectivity"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/types/known/emptypb"
)

type rpcCall struct {
	method  string
	md      metadata.MD
	request any
}

func TestGatewayRoutes(t *testing.T) {
	manager, cfg := testConfig(t)
	calls := make(chan rpcCall, 64)
	png := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, profileimage.MaxSize-8)...)
	const refreshCookie = "test-refresh"
	session := &authpb.AuthTokens{AccessToken: "test-access", RefreshToken: refreshCookie}
	profile := &seekerpb.SeekerProfile{Profile: &seekerpb.SeekerProfile_Profile{UserId: 42}}
	resume := &seekerpb.Resume{Id: 7, SeekerId: 42}
	company := &vacancypb.CompanyProfile{Company: &vacancypb.CompanyProfile_Company{CompanyName: "Example"}}
	vacancy := &vacancypb.Vacancy{Id: 7, Company: &vacancypb.Vacancy_Company{EmployerId: 42, Name: "Example"}}
	page := &vacancypb.Pagination{Limit: 12}
	appPage := &apppb.Pagination{Limit: 12}
	responses := map[string]any{
		authpb.AuthService_Register_FullMethodName:                      &authpb.RegisterResponse{Tokens: session},
		authpb.AuthService_Login_FullMethodName:                         &authpb.LoginResponse{Tokens: session},
		authpb.AuthService_Refresh_FullMethodName:                       &authpb.RefreshResponse{Tokens: session},
		vacancypb.VacancyService_ListVacancies_FullMethodName:           &vacancypb.ListVacanciesResponse{Items: []*vacancypb.Vacancy{vacancy}, Pagination: page},
		vacancypb.VacancyService_GetVacancy_FullMethodName:              &vacancypb.GetVacancyResponse{Vacancy: vacancy},
		vacancypb.VacancyService_CreateVacancy_FullMethodName:           &vacancypb.CreateVacancyResponse{Vacancy: vacancy},
		vacancypb.VacancyService_ListEmployerVacancies_FullMethodName:   &vacancypb.ListEmployerVacanciesResponse{Pagination: page},
		vacancypb.VacancyService_UpdateVacancy_FullMethodName:           &vacancypb.UpdateVacancyResponse{Vacancy: vacancy},
		vacancypb.VacancyService_DeleteVacancy_FullMethodName:           &emptypb.Empty{},
		vacancypb.VacancyService_ListCategories_FullMethodName:          &vacancypb.ListCategoriesResponse{},
		seekerpb.ResumeService_CreateResume_FullMethodName:              &seekerpb.CreateResumeResponse{Resume: resume},
		seekerpb.ResumeService_UpdateResume_FullMethodName:              &seekerpb.UpdateResumeResponse{Resume: resume},
		seekerpb.ResumeService_DeleteResume_FullMethodName:              &emptypb.Empty{},
		seekerpb.ResumeService_GetResume_FullMethodName:                 &seekerpb.GetResumeResponse{Resume: resume},
		seekerpb.ResumeService_ListResumes_FullMethodName:               &seekerpb.ListResumesResponse{},
		seekerpb.SeekerService_GetSeekerProfile_FullMethodName:          &seekerpb.GetSeekerProfileResponse{Profile: profile},
		seekerpb.SeekerService_UpdateSeekerProfile_FullMethodName:       &seekerpb.UpdateSeekerProfileResponse{Profile: profile},
		seekerpb.SeekerService_GetSeekerAvatar_FullMethodName:           &seekerpb.GetSeekerAvatarResponse{Content: png, ContentType: "image/png"},
		seekerpb.SeekerService_UploadSeekerAvatar_FullMethodName:        &emptypb.Empty{},
		seekerpb.SeekerService_DeleteSeekerAvatar_FullMethodName:        &emptypb.Empty{},
		vacancypb.CompanyService_GetCompanyProfile_FullMethodName:       &vacancypb.GetCompanyProfileResponse{Profile: company},
		vacancypb.CompanyService_UpdateCompanyProfile_FullMethodName:    &vacancypb.UpdateCompanyProfileResponse{Profile: company},
		vacancypb.CompanyService_GetCompanyLogo_FullMethodName:          &vacancypb.GetCompanyLogoResponse{Content: png, ContentType: "image/png"},
		vacancypb.CompanyService_UploadCompanyLogo_FullMethodName:       &emptypb.Empty{},
		vacancypb.CompanyService_DeleteCompanyLogo_FullMethodName:       &emptypb.Empty{},
		apppb.ApplicationService_CreateApplication_FullMethodName:       &apppb.CreateApplicationResponse{Application: &apppb.Application{Id: 1}},
		apppb.ApplicationService_UpdateApplicationStatus_FullMethodName: &apppb.UpdateApplicationStatusResponse{ApplicationId: 1, Status: &apppb.ApplicationStatus{Value: apppb.ApplicationStatusValue_APPLICATION_STATUS_REVIEWING}},
		apppb.ApplicationService_ListSeekerApplications_FullMethodName:  &apppb.ListSeekerApplicationsResponse{Pagination: appPage},
		apppb.ApplicationService_ListEmployerApplicants_FullMethodName:  &apppb.ListApplicantsResponse{Pagination: appPage},
		apppb.ApplicationService_ListVacancyApplicants_FullMethodName:   &apppb.ListApplicantsResponse{Pagination: appPage},
	}
	interceptor := func(ctx context.Context, req any, info *grpc.UnaryServerInfo, _ grpc.UnaryHandler) (any, error) {
		md, _ := metadata.FromIncomingContext(ctx)
		calls <- rpcCall{info.FullMethod, md, req}
		if _, ok := ctx.Deadline(); !ok {
			return nil, status.Error(codes.Internal, "missing gRPC deadline")
		}
		if req, ok := req.(*vacancypb.GetVacancyRequest); ok && req.GetId() == 404 {
			return nil, status.Error(codes.NotFound, "missing")
		}
		if req, ok := req.(*authpb.RefreshRequest); ok && req.GetRefreshToken() != refreshCookie {
			return nil, status.Error(codes.Unauthenticated, "invalid token")
		}
		return responses[info.FullMethod], nil
	}
	gw := testGateway(t, cfg, interceptor)
	seekerToken, err := manager.Generate(42, models.RoleSeeker, tokens.TokenTypeAccess)
	if err != nil {
		t.Fatal(err)
	}
	employerToken, err := manager.Generate(42, models.RoleEmployer, tokens.TokenTypeAccess)
	if err != nil {
		t.Fatal(err)
	}

	type route struct {
		method, path, rpc, role, body, want string
		code                                int
	}
	resumeBody := `{"title":"CV","target_position":"Go"}`
	seekerBody := `{"first_name":"Anna","last_name":"Example"}`
	companyBody := `{"company_name":"Example"}`
	routes := []route{
		{"GET", "/api/health", "", "", "", `"status":"ok"`, 200},
		{"POST", "/api/register", authpb.AuthService_Register_FullMethodName, "", `{"email":"a@example.org","password":"Password123","role":"seeker"}`, "{}", 201},
		{"POST", "/api/login", authpb.AuthService_Login_FullMethodName, "", `{"email":"a@example.org","password":"Password123"}`, "{}", 200},
		{"POST", "/api/refresh", authpb.AuthService_Refresh_FullMethodName, "", "", "{}", 200},
		{"POST", "/api/logout", "", "", "", "{}", 200},
		{"GET", "/api/me", "", "seeker", "", `"id":42`, 200},
		{"GET", "/api/vacancies", vacancypb.VacancyService_ListVacancies_FullMethodName, "", "", `"company_name":"Example"`, 200},
		{"GET", "/api/vacancies/7", vacancypb.VacancyService_GetVacancy_FullMethodName, "", "", `"salary_from":null`, 200},
		{"POST", "/api/vacancies", vacancypb.VacancyService_CreateVacancy_FullMethodName, "employer", `{"title":"Go"}`, `"categories":[]`, 201},
		{"GET", "/api/employer/vacancies", vacancypb.VacancyService_ListEmployerVacancies_FullMethodName, "employer", "", `"next_cursor":null`, 200},
		{"PATCH", "/api/vacancies/7", vacancypb.VacancyService_UpdateVacancy_FullMethodName, "employer", "{}", `"id":7`, 200},
		{"DELETE", "/api/vacancies/7", vacancypb.VacancyService_DeleteVacancy_FullMethodName, "employer", "", "", 204},
		{"GET", "/api/vacancy-categories", vacancypb.VacancyService_ListCategories_FullMethodName, "", "", `"data":[]`, 200},
		{"POST", "/api/resumes", seekerpb.ResumeService_CreateResume_FullMethodName, "seeker", resumeBody, `"id":7`, 201},
		{"PUT", "/api/resumes/7", seekerpb.ResumeService_UpdateResume_FullMethodName, "seeker", resumeBody, `"seeker_id":42`, 200},
		{"DELETE", "/api/resumes/7", seekerpb.ResumeService_DeleteResume_FullMethodName, "seeker", "", "", 204},
		{"GET", "/api/resumes/7", seekerpb.ResumeService_GetResume_FullMethodName, "seeker", "", `"skills":[]`, 200},
		{"GET", "/api/resumes?seeker_id=42", seekerpb.ResumeService_ListResumes_FullMethodName, "seeker", "", `"data":[]`, 200},
		{"GET", "/api/seekers", "", "employer", "", "404 page not found", 404},
		{"GET", "/api/seekers/42", seekerpb.SeekerService_GetSeekerProfile_FullMethodName, "", "", `"user_id":42`, 200},
		{"GET", "/api/seekers/42/avatar", seekerpb.SeekerService_GetSeekerAvatar_FullMethodName, "", "", "image", 200},
		{"POST", "/api/profile/seeker", seekerpb.SeekerService_UpdateSeekerProfile_FullMethodName, "seeker", seekerBody, `"user_id":42`, 200},
		{"PUT", "/api/profile/seeker", seekerpb.SeekerService_UpdateSeekerProfile_FullMethodName, "seeker", seekerBody, `"user_id":42`, 200},
		{"PUT", "/api/me/avatar", seekerpb.SeekerService_UploadSeekerAvatar_FullMethodName, "seeker", "avatar", "", 204},
		{"DELETE", "/api/me/avatar", seekerpb.SeekerService_DeleteSeekerAvatar_FullMethodName, "seeker", "", "", 204},
		{"GET", "/api/employers/42", vacancypb.CompanyService_GetCompanyProfile_FullMethodName, "", "", `"company_name":"Example"`, 200},
		{"GET", "/api/employers/42/logo", vacancypb.CompanyService_GetCompanyLogo_FullMethodName, "", "", "image", 200},
		{"POST", "/api/profile/employer", vacancypb.CompanyService_UpdateCompanyProfile_FullMethodName, "employer", companyBody, `"company_name":"Example"`, 200},
		{"PUT", "/api/profile/employer", vacancypb.CompanyService_UpdateCompanyProfile_FullMethodName, "employer", companyBody, `"company_name":"Example"`, 200},
		{"PUT", "/api/me/logo", vacancypb.CompanyService_UploadCompanyLogo_FullMethodName, "employer", "logo", "", 204},
		{"DELETE", "/api/me/logo", vacancypb.CompanyService_DeleteCompanyLogo_FullMethodName, "employer", "", "", 204},
		{"POST", "/api/vacancies/7/applications", apppb.ApplicationService_CreateApplication_FullMethodName, "seeker", `{"resume_id":7}`, `"id":1`, 201},
		{"GET", "/api/employer/applications", apppb.ApplicationService_ListEmployerApplicants_FullMethodName, "employer", "", `"items":[]`, 200},
		{"PATCH", "/api/employer/applications/1/status", apppb.ApplicationService_UpdateApplicationStatus_FullMethodName, "employer", `{"status":"reviewing"}`, `"status":"reviewing"`, 200},
		{"GET", "/api/seeker/applications", apppb.ApplicationService_ListSeekerApplications_FullMethodName, "seeker", "", `"items":[]`, 200},
		{"GET", "/api/vacancies/7/applicants", apppb.ApplicationService_ListVacancyApplicants_FullMethodName, "employer", "", `"items":[]`, 200},
		{"GET", "/metrics", "", "", "", "http_server_requests_total", 200},
	}
	for _, tc := range append(routes,
		route{"GET", "/api/me?unauthorized", "", "", "", `"unauthorized"`, 401},
		route{"GET", "/api/vacancies/404", vacancypb.VacancyService_GetVacancy_FullMethodName, "", "", `"vacancy not found"`, 404},
		route{"OPTIONS", "/api/me", "", "", "", "", 204},
	) {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			var body io.Reader = strings.NewReader(tc.body)
			var mediaType string
			if tc.body == "avatar" || tc.body == "logo" {
				body, mediaType = uploadBody(t, tc.body, png)
			}
			req := httptest.NewRequest(tc.method, tc.path, body)
			req.Header.Set("Origin", "http://localhost:8000")
			req.Header.Set("Content-Type", mediaType)
			req.Header.Set(rpcidentity.UserIDKey, "999")
			req.Header.Set(rpcidentity.RoleKey, "admin")
			req.Header.Set("X-Request-ID", "untrusted")
			switch tc.role {
			case "seeker":
				req.AddCookie(&http.Cookie{Name: "access_token", Value: seekerToken})
			case "employer":
				req.AddCookie(&http.Cookie{Name: "access_token", Value: employerToken})
			}
			req.AddCookie(&http.Cookie{Name: "csrf_token", Value: "csrf"})
			req.Header.Set("X-CSRF-Token", "csrf")
			req.AddCookie(&http.Cookie{Name: "refresh_token", Value: refreshCookie})

			rec := httptest.NewRecorder()
			gw.ServeHTTP(rec, req)
			if rec.Code != tc.code {
				t.Fatalf("code=%d want %d, body=%s", rec.Code, tc.code, rec.Body)
			}
			if rec.Header().Get("Access-Control-Allow-Origin") != "http://localhost:8000" {
				t.Error("missing CORS header")
			}
			id := rec.Header().Get("X-Request-ID")
			if id == "" || id == "untrusted" {
				t.Errorf("invalid generated request ID: %q", id)
			}
			if tc.want == "image" {
				if !bytes.Equal(rec.Body.Bytes(), png) || rec.Header().Get("Content-Type") != "image/png" {
					t.Fatal("incorrect image response")
				}
			} else if !strings.Contains(rec.Body.String(), tc.want) {
				t.Errorf("response missing %q", tc.want)
			}
			switch tc.path {
			case "/api/register", "/api/login", "/api/refresh", "/api/logout":
				checkCookies(t, rec.Result().Cookies(), tc.path == "/api/logout")
			}
			if tc.rpc == "" {
				select {
				case call := <-calls:
					t.Fatalf("unexpected RPC: %s", call.method)
				default:
				}
				return
			}
			select {
			case call := <-calls:
				if call.method != tc.rpc || !slices.Equal(call.md.Get("x-request-id"), []string{id}) {
					t.Fatalf("wrong RPC or request ID: %s, %v", call.method, call.md)
				}
				if tc.role == "" {
					if len(call.md.Get(rpcidentity.UserIDKey)) != 0 || len(call.md.Get(rpcidentity.RoleKey)) != 0 {
						t.Errorf("public request forwarded an identity: %v", call.md)
					}
				} else if !slices.Equal(call.md.Get(rpcidentity.UserIDKey), []string{"42"}) ||
					!slices.Equal(call.md.Get(rpcidentity.RoleKey), []string{tc.role}) {
					t.Errorf("wrong verified identity: %v", call.md)
				}
				switch req := call.request.(type) {
				case *seekerpb.UploadSeekerAvatarRequest:
					if !bytes.Equal(req.GetContent(), png) || req.GetContentType() != "image/png" {
						t.Error("wrong avatar sent")
					}
				case *vacancypb.UploadCompanyLogoRequest:
					if !bytes.Equal(req.GetContent(), png) || req.GetContentType() != "image/png" {
						t.Error("wrong logo sent")
					}
				}
			default:
				t.Fatal("handler did not reach gRPC")
			}
		})
	}

	req := httptest.NewRequest(http.MethodDelete, "/api/resumes/7", nil)
	req.AddCookie(&http.Cookie{Name: "access_token", Value: seekerToken})
	rec := httptest.NewRecorder()
	gw.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "csrf token missing") {
		t.Fatalf("CSRF got %d: %s", rec.Code, rec.Body)
	}
	select {
	case call := <-calls:
		t.Fatalf("CSRF request reached %s", call.method)
	default:
	}
}

func testConfig(t *testing.T) (*tokens.TokenManager, *config.GatewayConfig) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	manager, err := tokens.NewTokenManager(key, time.Minute, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	return manager, &config.GatewayConfig{
		AuthGRPCAddr: "passthrough:///auth", VacancyGRPCAddr: "passthrough:///vacancy",
		UserGRPCAddr: "passthrough:///seeker", ApplicationGRPCAddr: "passthrough:///application", NotificationGRPCAddr: "passthrough:///notification",
		JWTPublicKey: &key.PublicKey, GRPCTimeout: 5 * time.Second,
	}
}

func testGateway(t *testing.T, cfg *config.GatewayConfig, interceptor grpc.UnaryServerInterceptor) *gateway {
	t.Helper()
	return testGatewayWithResumes(t, cfg, interceptor, &seekerpb.UnimplementedResumeServiceServer{})
}

func testGatewayWithResumes(t *testing.T, cfg *config.GatewayConfig, interceptor grpc.UnaryServerInterceptor, resumes seekerpb.ResumeServiceServer) *gateway {
	t.Helper()
	backends := map[string]func(*grpc.Server){
		"auth": func(s *grpc.Server) { authpb.RegisterAuthServiceServer(s, &authpb.UnimplementedAuthServiceServer{}) },
		"vacancy": func(s *grpc.Server) {
			vacancypb.RegisterVacancyServiceServer(s, &vacancypb.UnimplementedVacancyServiceServer{})
			vacancypb.RegisterCompanyServiceServer(s, &vacancypb.UnimplementedCompanyServiceServer{})
		},
		"seeker": func(s *grpc.Server) {
			seekerpb.RegisterSeekerServiceServer(s, &seekerpb.UnimplementedSeekerServiceServer{})
			seekerpb.RegisterResumeServiceServer(s, resumes)
		},
		"application": func(s *grpc.Server) {
			apppb.RegisterApplicationServiceServer(s, &apppb.UnimplementedApplicationServiceServer{})
		},
	}
	listeners := map[string]*bufconn.Listener{}
	for name, register := range backends {
		listener := bufconn.Listen(1 << 20)
		s := grpc.NewServer(grpc.UnaryInterceptor(interceptor), grpc.MaxRecvMsgSize(profileimage.MaxRPCMessageSize))
		register(s)
		listeners[name] = listener
		go func() { _ = s.Serve(listener) }()
		t.Cleanup(s.Stop)
	}
	gw, err := buildGateway(t.Context(), cfg, grpc.WithContextDialer(func(ctx context.Context, address string) (net.Conn, error) {
		listener := listeners[address]
		if listener == nil {
			return nil, errors.New("backend offline")
		}
		return listener.DialContext(ctx)
	}))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := gw.Close(); err != nil {
			t.Error(err)
		}
		for _, conn := range gw.connections {
			if conn.GetState() != connectivity.Shutdown {
				t.Error("gRPC client connection did not close")
			}
		}
	})
	return gw
}

func uploadBody(t *testing.T, field string, content []byte) (io.Reader, string) {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	file, err := writer.CreateFormFile(field, "image.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return &body, writer.FormDataContentType()
}

func checkCookies(t *testing.T, cookies []*http.Cookie, cleared bool) {
	t.Helper()
	if len(cookies) != 3 {
		t.Fatalf("expected three session cookies, got %d", len(cookies))
	}
	for _, cookie := range cookies {
		path := "/"
		if cookie.Name == "refresh_token" {
			path = "/api/refresh"
		}
		if cookie.Path != path || cookie.HttpOnly != (cookie.Name != "csrf_token") ||
			cookie.SameSite != http.SameSiteLaxMode || (cookie.MaxAge < 0) != cleared {
			t.Errorf("unexpected session cookie attributes for %s", cookie.Name)
		}
	}
}

func TestGatewayUnavailableAndTimeout(t *testing.T) {
	_, cfg := testConfig(t)
	cfg.AuthGRPCAddr = "passthrough:///offline"
	cfg.GRPCTimeout = 100 * time.Millisecond
	gw := testGateway(t, cfg, func(ctx context.Context, _ any, info *grpc.UnaryServerInfo, _ grpc.UnaryHandler) (any, error) {
		switch info.FullMethod {
		case vacancypb.VacancyService_ListVacancies_FullMethodName:
			<-ctx.Done()
			return nil, status.FromContextError(ctx.Err()).Err()
		default:
			return nil, status.Error(codes.Unavailable, "private backend details")
		}
	})

	for _, tc := range []struct {
		method, path, body, message string
		code                        int
	}{
		{http.MethodPost, "/api/login", `{"email":"a@example.org","password":"Password123"}`, "service unavailable", 503},
		{http.MethodGet, "/api/vacancies", "", "service timeout", 504},
		{http.MethodGet, "/api/employers/42", "", "service unavailable", 503},
		{http.MethodGet, "/api/health", "", "ok", 200},
	} {
		t.Run(tc.path, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body)).WithContext(ctx)
			rec := httptest.NewRecorder()
			gw.ServeHTTP(rec, req)
			if ctx.Err() != nil || rec.Code != tc.code || !strings.Contains(rec.Body.String(), tc.message) ||
				strings.Contains(rec.Body.String(), "private backend details") || len(rec.Result().Cookies()) != 0 {
				t.Fatalf("status=%d, body=%s, context=%v", rec.Code, rec.Body, ctx.Err())
			}
		})
	}
}

func TestGatewayRejectsInvalidAccessTokensLocally(t *testing.T) {
	manager, cfg := testConfig(t)
	_, err := buildGateway(t.Context(), &config.GatewayConfig{GRPCTimeout: time.Second})
	if err == nil {
		t.Fatal("missing public key accepted")
	}
	gw := testGateway(t, cfg, func(_ context.Context, _ any, info *grpc.UnaryServerInfo, _ grpc.UnaryHandler) (any, error) {
		t.Errorf("invalid token unexpectedly reached %s", info.FullMethod)
		return nil, status.Error(codes.Internal, "unexpected call")
	})
	refresh, err := manager.Generate(42, models.RoleSeeker, tokens.TokenTypeRefresh)
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"garbage", refresh} {
		req := httptest.NewRequest(http.MethodGet, "/api/resumes/7", nil)
		req.AddCookie(&http.Cookie{Name: "access_token", Value: value})
		rec := httptest.NewRecorder()
		gw.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized || rec.Body.String() != "{\"error\":\"unauthorized\"}\n" {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body)
		}
	}
}

func TestServeHTTPDrainsActiveRequest(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	listener := bufconn.Listen(1 << 16)
	defer listener.Close()

	started := make(chan struct{})
	release := make(chan struct{})
	defer closeIfOpen(release)
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		select {
		case <-release:
			w.WriteHeader(http.StatusNoContent)
		case <-r.Context().Done():
		}
	})}
	stopped := make(chan error, 1)
	go func() { stopped <- serveHTTP(ctx, server, listener) }()

	transport := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return listener.DialContext(ctx)
		},
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 5 * time.Second}
	responses := make(chan int, 1)
	go func() {
		resp, err := client.Get("http://gateway.test")
		if err != nil {
			responses <- 0
			return
		}
		defer resp.Body.Close()
		responses <- resp.StatusCode
	}()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("test request did not start")
	}
	cancel()
	select {
	case err := <-stopped:
		t.Fatalf("stopped before request completed: %v", err)
	case <-time.After(10 * time.Millisecond):
	}
	close(release)
	if code := <-responses; code != http.StatusNoContent {
		t.Errorf("drained request returned %d", code)
	}
	select {
	case err := <-stopped:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("HTTP server did not shut down")
	}
}

func closeIfOpen(ch chan struct{}) {
	select {
	case <-ch:
	default:
		close(ch)
	}
}
