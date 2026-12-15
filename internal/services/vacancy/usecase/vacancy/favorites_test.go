package vacancy_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/apperrors"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/pagination"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
)

func TestVacancyUsecase_FavoritesAccess(t *testing.T) {
	const userID, vacancyID int64 = 10, 7
	for _, tc := range []struct {
		name string
		id   int64
		role models.Role
	}{
		{name: "missing identity", role: models.RoleSeeker},
		{name: "missing role", id: userID},
		{name: "employer", id: userID, role: models.RoleEmployer},
	} {
		t.Run(tc.name, func(t *testing.T) {
			uc, _, _ := setupUsecase(t)
			ctx := t.Context()
			addErr := uc.AddFavorite(ctx, tc.id, tc.role, vacancyID)
			removeErr := uc.RemoveFavorite(ctx, tc.id, tc.role, vacancyID)
			_, listErr := uc.ListFavorites(ctx, tc.id, tc.role, pagination.Params{Limit: 2})
			upsertErr := uc.UpsertNote(ctx, tc.id, tc.role, vacancyID, "test")
			deleteErr := uc.DeleteNote(ctx, tc.id, tc.role, vacancyID)
			for method, err := range map[string]error{"add": addErr, "remove": removeErr, "list": listErr, "upsert note": upsertErr, "delete note": deleteErr} {
				if !errors.Is(err, apperrors.ErrForbidden) {
					t.Errorf("%s: got %v, want ErrForbidden", method, err)
				}
			}
		})
	}
}

func TestVacancyUsecase_FavoriteMembership(t *testing.T) {
	const userID, vacancyID int64 = 10, 7
	uc, repo, _ := setupUsecase(t)
	ctx := t.Context()
	repo.EXPECT().AddFavorite(ctx, userID, vacancyID).Return(nil).Times(2)
	for range 2 {
		if err := uc.AddFavorite(ctx, userID, models.RoleSeeker, vacancyID); err != nil {
			t.Fatal(err)
		}
	}
	repo.EXPECT().RemoveFavorite(ctx, userID, vacancyID).Return(nil).Times(2)
	for range 2 {
		if err := uc.RemoveFavorite(ctx, userID, models.RoleSeeker, vacancyID); err != nil {
			t.Fatal(err)
		}
	}
}

func TestVacancyUsecase_FavoritesRepositoryErrors(t *testing.T) {
	const userID, vacancyID int64 = 10, 7
	uc, repo, _ := setupUsecase(t)
	ctx := t.Context()
	repoErr := errors.New("database unavailable")
	params := pagination.Params{Limit: 2}
	repo.EXPECT().AddFavorite(ctx, userID, vacancyID).Return(apperrors.ErrNotFound)
	if err := uc.AddFavorite(ctx, userID, models.RoleSeeker, vacancyID); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("add: got %v, want ErrNotFound", err)
	}
	repo.EXPECT().AddFavorite(ctx, userID, vacancyID).Return(repoErr)
	repo.EXPECT().RemoveFavorite(ctx, userID, vacancyID).Return(repoErr)
	repo.EXPECT().ListFavorites(ctx, userID, pagination.Params{Limit: 3, Sort: pagination.SortNewest}).Return(nil, int64(0), repoErr)
	addErr := uc.AddFavorite(ctx, userID, models.RoleSeeker, vacancyID)
	removeErr := uc.RemoveFavorite(ctx, userID, models.RoleSeeker, vacancyID)
	_, listErr := uc.ListFavorites(ctx, userID, models.RoleSeeker, params)
	for method, err := range map[string]error{"add": addErr, "remove": removeErr, "list": listErr} {
		if !errors.Is(err, repoErr) {
			t.Errorf("%s: got %v, want %v", method, err, repoErr)
		}
	}
}

func TestVacancyUsecase_FavoritesValidation(t *testing.T) {
	const userID int64 = 10
	uc, _, _ := setupUsecase(t)
	ctx := t.Context()
	addErr := uc.AddFavorite(ctx, userID, models.RoleSeeker, 0)
	removeErr := uc.RemoveFavorite(ctx, userID, models.RoleSeeker, -1)
	for method, err := range map[string]error{"add": addErr, "remove": removeErr} {
		if !errors.Is(err, apperrors.ErrInvalidInput) {
			t.Errorf("%s: got %v, want ErrInvalidInput", method, err)
		}
	}

	for _, params := range []pagination.Params{
		{},
		{Limit: 2, Sort: pagination.SortOldest},
		{Limit: 2, Cursor: &pagination.Cursor{ID: 7}},
		{Limit: 2, Cursor: &pagination.Cursor{ID: 7, CreatedAt: time.Now(), Sort: pagination.SortOldest}},
	} {
		if _, err := uc.ListFavorites(ctx, userID, models.RoleSeeker, params); !errors.Is(err, apperrors.ErrInvalidInput) {
			t.Errorf("params %+v: got %v, want ErrInvalidInput", params, err)
		}
	}
}

func TestVacancyUsecase_ListFavoritesPagination(t *testing.T) {
	const userID int64 = 10
	const limit = 2
	uc, repo, _ := setupUsecase(t)
	ctx := t.Context()
	stamp := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	items := []models.FavoriteVacancy{
		{Vacancy: models.Vacancy{ID: 9, CreatedAt: stamp.Add(-time.Hour)}, FavoritedAt: stamp},
		{Vacancy: models.Vacancy{ID: 7, CreatedAt: stamp.Add(-2 * time.Hour)}, FavoritedAt: stamp},
		{Vacancy: models.Vacancy{ID: 4, CreatedAt: stamp.Add(-3 * time.Hour)}, FavoritedAt: stamp},
	}
	repo.EXPECT().ListFavorites(ctx, userID, pagination.Params{Limit: limit + 1, Sort: pagination.SortNewest}).
		Return(items, int64(len(items)), nil)
	first, err := uc.ListFavorites(ctx, userID, models.RoleSeeker, pagination.Params{Limit: limit})
	if err != nil || len(first.Items) != limit || first.Items[0].Vacancy.ID != 9 || first.Items[1].Vacancy.ID != 7 ||
		first.Pagination.Total != 3 || first.Pagination.Limit != limit || first.Pagination.NextCursor == nil {
		t.Fatalf("first page = %+v, err = %v", first, err)
	}

	pageLimit := limit
	params, err := pagination.NewParams(&pageLimit, first.Pagination.NextCursor)
	if err != nil {
		t.Fatal(err)
	}
	if *params.Cursor != (pagination.Cursor{ID: 7, CreatedAt: stamp, Sort: pagination.SortNewest}) {
		t.Fatalf("cursor = %+v", params.Cursor)
	}
	repo.EXPECT().ListFavorites(ctx, userID, pagination.Params{Limit: limit + 1, Sort: pagination.SortNewest, Cursor: params.Cursor}).
		Return(items[limit:], int64(len(items)), nil)
	last, err := uc.ListFavorites(ctx, userID, models.RoleSeeker, params)
	if err != nil || len(last.Items) != 1 || last.Items[0].Vacancy.ID != 4 ||
		last.Pagination.Total != 3 || last.Pagination.NextCursor != nil {
		t.Fatalf("last page = %+v, err = %v", last, err)
	}
}

func TestVacancyUsecase_ListFavoritesEmpty(t *testing.T) {
	const userID int64 = 10
	uc, repo, _ := setupUsecase(t)
	ctx := t.Context()
	repo.EXPECT().ListFavorites(ctx, userID, pagination.Params{Limit: 3, Sort: pagination.SortNewest}).
		Return(nil, int64(0), nil)
	page, err := uc.ListFavorites(ctx, userID, models.RoleSeeker, pagination.Params{Limit: 2})
	if err != nil || page.Items == nil || len(page.Items) != 0 || page.Pagination.Total != 0 || page.Pagination.NextCursor != nil {
		t.Fatalf("page = %+v, err = %v", page, err)
	}
}

func TestVacancyUsecase_Notes(t *testing.T) {
	const userID, vacancyID int64 = 10, 7
	const limit = 1000
	uc, repo, _ := setupUsecase(t)
	ctx := t.Context()
	body := strings.Repeat("я", limit)
	for _, invalid := range []string{"", " \t\n\u2003", body + "я"} {
		if err := uc.UpsertNote(ctx, userID, models.RoleSeeker, vacancyID, invalid); !errors.Is(err, apperrors.ErrInvalidInput) {
			t.Fatalf("invalid note: %v", err)
		}
	}
	repo.EXPECT().UpsertNote(ctx, userID, vacancyID, body).Return(nil)
	repo.EXPECT().DeleteNote(ctx, userID, vacancyID).Return(nil)
	if err := uc.UpsertNote(ctx, userID, models.RoleSeeker, vacancyID, body); err != nil {
		t.Fatalf("upsert note: %v", err)
	}
	if err := uc.DeleteNote(ctx, userID, models.RoleSeeker, vacancyID); err != nil {
		t.Fatal(err)
	}
}
