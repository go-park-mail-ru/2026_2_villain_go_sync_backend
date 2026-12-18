package vacancy

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/apperrors"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
)

const maxVacancyNoteLength = 1000

func (u *VacancyUsecase) UpsertNote(ctx context.Context, userID int64, role models.Role, vacancyID int64, body string) error {
	if err := validateFavoriteTarget(userID, role, vacancyID); err != nil {
		return err
	}
	if strings.TrimSpace(body) == "" || strings.ContainsRune(body, 0) || !utf8.ValidString(body) || utf8.RuneCountInString(body) > maxVacancyNoteLength {
		return apperrors.ErrInvalidInput
	}
	return u.vacancies.UpsertNote(ctx, userID, vacancyID, body)
}

func (u *VacancyUsecase) DeleteNote(ctx context.Context, userID int64, role models.Role, vacancyID int64) error {
	if err := validateFavoriteTarget(userID, role, vacancyID); err != nil {
		return err
	}
	return u.vacancies.DeleteNote(ctx, userID, vacancyID)
}
