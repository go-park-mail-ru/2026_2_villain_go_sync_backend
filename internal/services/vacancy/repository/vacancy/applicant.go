package vacancy

import (
	"context"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/pagination"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/repository/applicants"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
)

func (r *PostgresRepository) IsOwner(ctx context.Context, vacancyID, employerID int64) (bool, error) {
	return applicants.IsOwner(ctx, r.pool, vacancyID, employerID)
}

func (r *PostgresRepository) ListByVacancyID(ctx context.Context, vacancyID int64, params pagination.Params) ([]models.Applicant, int64, error) {
	return applicants.ListByVacancy(ctx, r.pool, vacancyID, params)
}

func (r *PostgresRepository) ListByEmployerID(ctx context.Context, employerID int64, params pagination.Params) ([]models.Applicant, int64, error) {
	return applicants.ListByEmployer(ctx, r.pool, employerID, "", params)
}
