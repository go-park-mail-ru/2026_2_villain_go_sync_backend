package vacancy

import (
	"context"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/apperrors"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/pagination"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
)

func (u *VacancyUsecase) AddFavorite(ctx context.Context, userID int64, role models.Role, vacancyID int64) error {
	if err := validateFavoriteTarget(userID, role, vacancyID); err != nil {
		return err
	}
	return u.vacancies.AddFavorite(ctx, userID, vacancyID)
}

func (u *VacancyUsecase) RemoveFavorite(ctx context.Context, userID int64, role models.Role, vacancyID int64) error {
	if err := validateFavoriteTarget(userID, role, vacancyID); err != nil {
		return err
	}
	return u.vacancies.RemoveFavorite(ctx, userID, vacancyID)
}

func (u *VacancyUsecase) IsFavorite(ctx context.Context, userID int64, role models.Role, vacancyID int64) (bool, error) {
	if err := validateFavoriteTarget(userID, role, vacancyID); err != nil {
		return false, err
	}
	return u.vacancies.IsFavorite(ctx, userID, vacancyID)
}

func (u *VacancyUsecase) ListFavorites(ctx context.Context, userID int64, role models.Role, params pagination.Params) (pagination.Response[models.FavoriteVacancy], error) {
	var empty pagination.Response[models.FavoriteVacancy]
	if !canUseFavorites(userID, role) {
		return empty, apperrors.ErrForbidden
	}
	if !pagination.ValidLimit(params.Limit) || (params.Sort != "" && params.Sort != pagination.SortNewest) {
		return empty, apperrors.ErrInvalidInput
	}
	if params.Cursor != nil && (params.Cursor.ID <= 0 || params.Cursor.CreatedAt.IsZero()) {
		return empty, apperrors.ErrInvalidInput
	}
	if err := params.SetSort(pagination.SortNewest); err != nil {
		return empty, apperrors.ValidationError(err.Error())
	}

	items, total, err := u.vacancies.ListFavorites(ctx, userID, params.WithLookahead())
	if err != nil {
		return empty, err
	}
	return pagination.NewPage(items, params.Limit, total, func(item models.FavoriteVacancy) pagination.Cursor {
		return pagination.Cursor{Sort: params.Sort, CreatedAt: item.FavoritedAt, ID: item.Vacancy.ID}
	})
}

func validateFavoriteTarget(userID int64, role models.Role, vacancyID int64) error {
	if !canUseFavorites(userID, role) {
		return apperrors.ErrForbidden
	}
	if vacancyID <= 0 {
		return apperrors.ErrInvalidInput
	}
	return nil
}

func canUseFavorites(userID int64, role models.Role) bool {
	return userID > 0 && role.IsSeeker()
}
