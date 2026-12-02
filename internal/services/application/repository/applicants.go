package application

import (
	"context"
	"errors"
	"fmt"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/apperrors"
	dto "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/application"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/pagination"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/repository/applicants"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"github.com/jackc/pgx/v5"
)

func (r *PostgresRepository) ListEmployerApplicants(ctx context.Context, employerID int64, query string, params pagination.Params, filters dto.ApplicantFilters) ([]models.Applicant, int64, error) {
	return applicants.ListEmployerApplicants(ctx, r.pool, employerID, query, params, filters)
}

func (r *PostgresRepository) ListVacancyApplicants(ctx context.Context, employerID, vacancyID int64, query string, params pagination.Params, filters dto.ApplicantFilters) ([]models.Applicant, int64, error) {
	return applicants.ListOwnedVacancy(ctx, r.pool, vacancyID, employerID, query, params, filters)
}

func (r *PostgresRepository) GetRoleByID(ctx context.Context, userID int64) (models.Role, error) {
	var role models.Role
	err := r.pool.QueryRow(ctx, "SELECT role FROM app_user WHERE user_id = $1", userID).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", apperrors.ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("get application actor role: %w", err)
	}
	return role, nil
}
