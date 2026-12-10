package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	pb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/auth/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func findCookie(cookies []*http.Cookie, name string) *http.Cookie {
	for _, c := range cookies {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func TestRegister_Success(t *testing.T) {
	client := &stubAuthClient{
		registerFn: func(ctx context.Context, req *pb.RegisterRequest) (*pb.RegisterResponse, error) {
			return &pb.RegisterResponse{Tokens: &pb.AuthTokens{AccessToken: "test-access", RefreshToken: "test-refresh"}}, nil
		},
	}
	h := NewAuthHandler(client)

	body := `{"email":"test@example.com","password":"Password123","role":"seeker"}`
	request := httptest.NewRequest(http.MethodPost, "/api/register", strings.NewReader(body))
	recorder := httptest.NewRecorder()

	h.Register(recorder, request)

	if recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body = %s", recorder.Code, http.StatusCreated, recorder.Body.String())
	}

	cookies := recorder.Result().Cookies()
	access := findCookie(cookies, "access_token")
	refresh := findCookie(cookies, "refresh_token")

	if access == nil || access.Value != "test-access" || access.Path != "/" || !access.HttpOnly || access.SameSite != http.SameSiteLaxMode {
		t.Error("access_token cookie missing or wrong")
	}
	if refresh == nil || refresh.Value != "test-refresh" || refresh.Path != "/api/refresh" || !refresh.HttpOnly || refresh.SameSite != http.SameSiteLaxMode {
		t.Error("refresh_token cookie missing or wrong")
	}
	csrf := findCookie(cookies, "csrf_token")
	if csrf == nil || csrf.Value == "" || csrf.Path != "/" || csrf.HttpOnly || csrf.SameSite != http.SameSiteLaxMode {
		t.Error("csrf_token cookie missing or wrong")
	}
	if recorder.Body.String() != "{}\n" {
		t.Errorf("response body = %q, want empty JSON object", recorder.Body.String())
	}
}

func TestRegister_Errors(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		mockErr    error
		wantStatus int
	}{
		{
			name:       "invalid JSON",
			body:       `{`,
			mockErr:    nil,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "invalid request format",
			body:       `{"email":"invalid","password":"short","role":"seeker"}`,
			mockErr:    status.Error(codes.InvalidArgument, "invalid request"),
			wantStatus: http.StatusUnprocessableEntity,
		},
		{
			name:       "invalid role",
			body:       `{"email":"test@example.com","password":"Password123","role":"admin"}`,
			mockErr:    status.Error(codes.InvalidArgument, "invalid role"),
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "email taken",
			body:       `{"email":"test@example.com","password":"Password123","role":"seeker"}`,
			mockErr:    status.Error(codes.AlreadyExists, "email already taken"),
			wantStatus: http.StatusConflict,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := &stubAuthClient{
				registerFn: func(ctx context.Context, req *pb.RegisterRequest) (*pb.RegisterResponse, error) {
					return nil, tt.mockErr
				},
			}
			h := NewAuthHandler(client)

			request := httptest.NewRequest(http.MethodPost, "/api/register", strings.NewReader(tt.body))
			recorder := httptest.NewRecorder()

			h.Register(recorder, request)

			if recorder.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d; body = %s", recorder.Code, tt.wantStatus, recorder.Body.String())
			}
		})
	}
}

func TestLogin_Success(t *testing.T) {
	client := &stubAuthClient{
		loginFn: func(ctx context.Context, req *pb.LoginRequest) (*pb.LoginResponse, error) {
			return &pb.LoginResponse{Tokens: &pb.AuthTokens{AccessToken: "test-access", RefreshToken: "test-refresh"}}, nil
		},
	}
	h := NewAuthHandler(client)

	request := httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader(`{"email":"test@example.com","password":"Password123"}`))
	recorder := httptest.NewRecorder()

	h.Login(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", recorder.Code, http.StatusOK, recorder.Body.String())
	}

	cookies := recorder.Result().Cookies()
	if findCookie(cookies, "access_token") == nil {
		t.Error("access_token cookie missing")
	}
	if findCookie(cookies, "refresh_token") == nil {
		t.Error("refresh_token cookie missing")
	}
}

func TestLogin_Errors(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		mockErr    error
		wantStatus int
	}{
		{
			name:       "invalid credentials",
			body:       `{"email":"test@example.com","password":"Password123"}`,
			mockErr:    status.Error(codes.Unauthenticated, "invalid credentials"),
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "invalid format",
			body:       `{"email":"invalid","password":"short"}`,
			mockErr:    status.Error(codes.InvalidArgument, "invalid request"),
			wantStatus: http.StatusUnprocessableEntity,
		},
		{
			name:       "database timeout",
			body:       `{"email":"test@example.com","password":"Password123"}`,
			mockErr:    status.Error(codes.DeadlineExceeded, "deadline exceeded"),
			wantStatus: http.StatusGatewayTimeout,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := &stubAuthClient{
				loginFn: func(ctx context.Context, req *pb.LoginRequest) (*pb.LoginResponse, error) {
					return nil, tt.mockErr
				},
			}
			h := NewAuthHandler(client)

			request := httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader(tt.body))
			recorder := httptest.NewRecorder()

			h.Login(recorder, request)

			if recorder.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", recorder.Code, tt.wantStatus)
			}
			if len(recorder.Result().Cookies()) != 0 {
				t.Error("no cookies should be set on failed login")
			}
		})
	}
}

func TestRefresh_Success(t *testing.T) {
	client := &stubAuthClient{
		refreshFn: func(ctx context.Context, req *pb.RefreshRequest) (*pb.RefreshResponse, error) {
			return &pb.RefreshResponse{Tokens: &pb.AuthTokens{AccessToken: "new-access", RefreshToken: "new-refresh"}}, nil
		},
	}
	h := NewAuthHandler(client)

	request := httptest.NewRequest(http.MethodPost, "/api/refresh", nil)
	request.AddCookie(&http.Cookie{Name: "refresh_token", Value: "valid-refresh"})
	recorder := httptest.NewRecorder()

	h.Refresh(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}

	cookies := recorder.Result().Cookies()
	access := findCookie(cookies, "access_token")
	if access == nil || access.Value != "new-access" {
		t.Error("access_token cookie missing or wrong")
	}
}

func TestRefresh_Errors(t *testing.T) {
	tests := []struct {
		name       string
		cookieVal  string
		mockErr    error
		wantStatus int
	}{
		{
			name:       "no cookie",
			cookieVal:  "",
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "invalid token",
			cookieVal:  "garbage",
			mockErr:    status.Error(codes.Unauthenticated, "unauthorized"),
			wantStatus: http.StatusUnauthorized,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := &stubAuthClient{
				refreshFn: func(ctx context.Context, req *pb.RefreshRequest) (*pb.RefreshResponse, error) {
					return nil, tt.mockErr
				},
			}
			h := NewAuthHandler(client)

			request := httptest.NewRequest(http.MethodPost, "/api/refresh", nil)
			if tt.cookieVal != "" {
				request.AddCookie(&http.Cookie{Name: "refresh_token", Value: tt.cookieVal})
			}
			recorder := httptest.NewRecorder()

			h.Refresh(recorder, request)

			if recorder.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", recorder.Code, tt.wantStatus)
			}
		})
	}
}
