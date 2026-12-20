package delivery

import (
	"crypto/rand"
	"crypto/rsa"
	"fmt"
	"strings"
	"testing"
	"time"

	pb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/auth/v1"
	user "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/auth/repository"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/auth/security"
	usecase "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/auth/usecase"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"github.com/jackc/pgx/v5/pgconn"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestAuthRPCSession(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	manager, err := security.NewTokenManager(key, time.Minute, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	h := NewAuthGRPCHandler(usecase.NewAuthUsecase(user.NewMemoryRepository(), manager))
	ctx := t.Context()
	register := &pb.RegisterRequest{Email: "test@example.com", Password: "Password123", Role: "seeker"}
	login := &pb.LoginRequest{Email: register.Email, Password: register.Password}

	registered, err := h.Register(ctx, register)
	if err != nil {
		t.Fatal(err)
	}
	loggedIn, err := h.Login(ctx, login)
	if err != nil {
		t.Fatal(err)
	}
	refreshed, err := h.Refresh(ctx, &pb.RefreshRequest{RefreshToken: loggedIn.GetTokens().GetRefreshToken()})
	if err != nil {
		t.Fatal(err)
	}
	for _, session := range []*pb.AuthTokens{registered.GetTokens(), loggedIn.GetTokens(), refreshed.GetTokens()} {
		for typ, token := range map[security.TokenType]string{
			security.TokenTypeAccess: session.GetAccessToken(), security.TokenTypeRefresh: session.GetRefreshToken(),
		} {
			claims, err := manager.Parse(token, typ)
			if err != nil || claims.UserID != 1 || claims.Role != models.RoleSeeker {
				t.Fatalf("%s claims = %v, error = %v", typ, claims, err)
			}
		}
	}

	invalidLogin := &pb.LoginRequest{Email: register.Email, Password: "WrongPassword123"}
	invalidRole := &pb.RegisterRequest{Email: register.Email, Password: register.Password, Role: "admin"}
	for _, tt := range []struct {
		name string
		call func() error
		code codes.Code
	}{
		{"invalid registration", func() error { _, err := h.Register(ctx, nil); return err }, codes.InvalidArgument},
		{"invalid role", func() error { _, err := h.Register(ctx, invalidRole); return err }, codes.InvalidArgument},
		{"duplicate email", func() error { _, err := h.Register(ctx, register); return err }, codes.AlreadyExists},
		{"invalid login", func() error { _, err := h.Login(ctx, nil); return err }, codes.InvalidArgument},
		{"wrong password", func() error { _, err := h.Login(ctx, invalidLogin); return err }, codes.Unauthenticated},
		{"missing refresh token", func() error { _, err := h.Refresh(ctx, nil); return err }, codes.Unauthenticated},
		{"access token as refresh", func() error {
			_, err := h.Refresh(ctx, &pb.RefreshRequest{RefreshToken: loggedIn.GetTokens().GetAccessToken()})
			return err
		}, codes.Unauthenticated},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.call(); status.Code(err) != tt.code {
				t.Errorf("error = %v, want %s", err, tt.code)
			}
		})
	}
}

func TestRegisterRejectsInvalidCredentials(t *testing.T) {
	h := NewAuthGRPCHandler(nil)
	for _, tt := range []struct {
		name     string
		email    string
		password string
	}{
		{"invalid email", "invalid", "Password123"},
		{"long email", strings.Repeat("a", 254) + "@example.com", "Password123"},
		{"short password", "test@example.com", "Pass1"},
		{"long password", "test@example.com", "Password123" + strings.Repeat("a", 72)},
		{"no uppercase", "test@example.com", "password123"},
		{"no lowercase", "test@example.com", "PASSWORD123"},
		{"no digit", "test@example.com", "PasswordLong"},
		{"invalid characters", "test@example.com", "Password 123"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := h.Register(t.Context(), &pb.RegisterRequest{
				Email: tt.email, Password: tt.password, Role: "seeker",
			})
			if status.Code(err) != codes.InvalidArgument {
				t.Fatalf("error = %v, want InvalidArgument", err)
			}
		})
	}
}

func TestLoginDatabaseTimeout(t *testing.T) {
	const email = "test@example.com"
	for _, tc := range []struct {
		name string
		code string
	}{
		{name: "statement timeout", code: "57014"},
		{name: "lock timeout", code: "55P03"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := usecase.NewMockUserRepository(gomock.NewController(t))
			repo.EXPECT().GetByEmail(gomock.Any(), email).
				Return(models.User{}, fmt.Errorf("select user: %w", &pgconn.PgError{Code: tc.code}))
			h := NewAuthGRPCHandler(usecase.NewAuthUsecase(repo, nil))
			_, err := h.Login(t.Context(), &pb.LoginRequest{Email: email, Password: "Password123"})
			if status.Code(err) != codes.DeadlineExceeded {
				t.Fatalf("error = %v, want DeadlineExceeded", err)
			}
		})
	}
}
