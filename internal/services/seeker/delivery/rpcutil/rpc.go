package rpcutil

import (
	"context"
	"errors"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/apperrors"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/rpcerrors"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/rpcidentity"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func Identity(ctx context.Context) (int, models.Role, error) {
	id, role, ok := rpcidentity.FromIncomingContext(ctx)
	if !ok || int64(int(id)) != id {
		return 0, "", status.Error(codes.Unauthenticated, "invalid user identity")
	}
	return int(id), role, nil
}

func ID(value int64, message string) (int, error) {
	if value <= 0 || int64(int(value)) != value {
		return 0, status.Error(codes.InvalidArgument, message)
	}
	return int(value), nil
}

func Error(err error, notFoundMessage string) error {
	switch {
	case errors.Is(err, context.Canceled):
		return status.Error(codes.Canceled, "request canceled")
	case errors.Is(err, context.DeadlineExceeded), rpcerrors.IsPostgresTimeout(err):
		return status.Error(codes.DeadlineExceeded, "deadline exceeded")
	case errors.Is(err, apperrors.ErrNotFound), errors.Is(err, apperrors.ErrNotOwner):
		return status.Error(codes.NotFound, notFoundMessage)
	case errors.Is(err, apperrors.ErrForbidden):
		return status.Error(codes.PermissionDenied, "forbidden")
	case errors.Is(err, apperrors.ErrInvalidInput):
		return status.Error(codes.InvalidArgument, err.Error())
	default:
		return status.Error(codes.Internal, "internal server error")
	}
}
