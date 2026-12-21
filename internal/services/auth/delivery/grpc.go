package delivery

import (
	"context"
	"errors"

	pb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/auth/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/apperrors"
	authUsecase "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/auth/usecase"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/rpcerrors"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type AuthGRPCHandler struct {
	pb.UnimplementedAuthServiceServer
	auth *authUsecase.AuthUsecase
}

func NewAuthGRPCHandler(auth *authUsecase.AuthUsecase) *AuthGRPCHandler {
	return &AuthGRPCHandler{auth: auth}
}

func (h *AuthGRPCHandler) Register(ctx context.Context, req *pb.RegisterRequest) (*pb.RegisterResponse, error) {
	if err := validateCredentials(req.GetEmail(), req.GetPassword()); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	role := models.Role(req.GetRole())
	if !role.IsValid() {
		return nil, status.Error(codes.InvalidArgument, "invalid role")
	}

	tokens, err := h.auth.Register(ctx, req.GetEmail(), req.GetPassword(), role)
	if err != nil {
		if errors.Is(err, apperrors.ErrEmailTaken) {
			return nil, status.Error(codes.AlreadyExists, "email already taken")
		}
		return nil, authRPCError(err)
	}

	return &pb.RegisterResponse{
		Tokens: &pb.AuthTokens{
			AccessToken:  tokens.Access,
			RefreshToken: tokens.Refresh,
		},
	}, nil
}

func (h *AuthGRPCHandler) Login(ctx context.Context, req *pb.LoginRequest) (*pb.LoginResponse, error) {
	if !isValidEmail(req.GetEmail()) || req.GetPassword() == "" {
		return nil, status.Error(codes.InvalidArgument, "invalid request")
	}

	tokens, err := h.auth.Login(ctx, req.GetEmail(), req.GetPassword())
	if err != nil {
		if errors.Is(err, authUsecase.ErrInvalidCredentials) {
			return nil, status.Error(codes.Unauthenticated, "invalid credentials")
		}
		return nil, authRPCError(err)
	}

	return &pb.LoginResponse{
		Tokens: &pb.AuthTokens{
			AccessToken:  tokens.Access,
			RefreshToken: tokens.Refresh,
		},
	}, nil
}

func (h *AuthGRPCHandler) Refresh(ctx context.Context, req *pb.RefreshRequest) (*pb.RefreshResponse, error) {
	tokens, err := h.auth.Refresh(ctx, req.GetRefreshToken())
	if err != nil {
		if errors.Is(err, authUsecase.ErrInvalidToken) {
			return nil, status.Error(codes.Unauthenticated, "unauthorized")
		}
		return nil, authRPCError(err)
	}

	return &pb.RefreshResponse{
		Tokens: &pb.AuthTokens{
			AccessToken:  tokens.Access,
			RefreshToken: tokens.Refresh,
		},
	}, nil
}

func authRPCError(err error) error {
	switch {
	case errors.Is(err, context.Canceled):
		return status.Error(codes.Canceled, "request canceled")
	case errors.Is(err, context.DeadlineExceeded), rpcerrors.IsPostgresTimeout(err):
		return status.Error(codes.DeadlineExceeded, "deadline exceeded")
	default:
		return status.Error(codes.Internal, "internal error")
	}
}
