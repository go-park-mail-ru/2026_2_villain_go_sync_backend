package usecase

import (
	"context"
	"fmt"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/apperrors"
)

type ProductUsers interface {
	AllExist(context.Context, []int64) (bool, error)
}

func requireUser(ctx context.Context, users ProductUsers, userID int64) error {
	return requireUsers(ctx, users, []int64{userID})
}

func requireUsers(ctx context.Context, users ProductUsers, userIDs []int64) error {
	if len(userIDs) == 0 {
		return nil
	}
	for _, userID := range userIDs {
		if userID <= 0 {
			return apperrors.ValidationError("user id must be positive")
		}
	}
	if users == nil {
		return apperrors.ErrDependencyUnavailable
	}
	exists, err := users.AllExist(ctx, userIDs)
	if err != nil {
		return fmt.Errorf("%w: %w", apperrors.ErrDependencyUnavailable, err)
	}
	if !exists {
		return apperrors.ValidationError("product user does not exist")
	}
	return nil
}
