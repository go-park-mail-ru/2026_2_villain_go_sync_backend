package applicants

import (
	"context"
	"fmt"
	"strings"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/apperrors"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/pagination"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"github.com/jackc/pgx/v5"
)

const (
	vacancyOwnerQuery = `SELECT EXISTS(SELECT 1 FROM vacancy WHERE vacancy_id = $1 AND employer_id = $2)`

	applicantsFrom = `
		  FROM application AS a
		  JOIN application_resume_snapshot AS snapshot ON snapshot.application_id = a.application_id
		  JOIN seeker_profile AS sp ON a.seeker_id = sp.user_id
		  JOIN vacancy_history AS vh ON vh.vacancy_id = a.vacancy_id AND vh.version = a.vacancy_version
		  JOIN vacancy AS v ON v.vacancy_id = a.vacancy_id
	`

	applicantsSelectQuery = `
		SELECT COALESCE(sp.first_name, ''), COALESCE(sp.last_name, ''),
		       COALESCE(latest_status.status, 'created'),
		       a.created_at, snapshot.title, a.application_id, a.vacancy_id, vh.title,
		       a.seeker_id, snapshot.source_resume_id, a.cover_letter,
		       COALESCE(sp.avatar_key, ''), a.updated_at, a.vacancy_version,
		       latest_status.status_history_id, latest_status.comment, latest_status.changed_at,
		       latest_status.changed_by, latest_status.reason_code
	` + applicantsFrom + `
		  LEFT JOIN (
		      SELECT DISTINCT ON (application_id)
		             application_id, status_history_id, status, comment, changed_at, changed_by, reason_code
		        FROM application_status_history
		       ORDER BY application_id, changed_at DESC, status_history_id DESC
		  ) AS latest_status ON latest_status.application_id = a.application_id
	`
	applicantsOrder  = ` ORDER BY a.created_at DESC, a.application_id DESC`
	applicantsSearch = ` AND (
		   strpos(lower(COALESCE(sp.first_name, '')), lower($2)) > 0
		OR strpos(lower(COALESCE(sp.last_name, '')), lower($2)) > 0
		OR strpos(lower(concat_ws(' ', sp.first_name, sp.last_name)), lower($2)) > 0
		OR strpos(lower(vh.title), lower($2)) > 0
		OR strpos(lower(snapshot.title), lower($2)) > 0
		OR strpos(lower(COALESCE(snapshot.target_position, '')), lower($2)) > 0
	)`
	vacancyApplicantsFilter      = ` WHERE a.vacancy_id = $1`
	employerApplicantsFilter     = ` WHERE v.employer_id = $1`
	vacancyApplicantsQuery       = applicantsSelectQuery + vacancyApplicantsFilter
	employerApplicantsQuery      = applicantsSelectQuery + employerApplicantsFilter
	countVacancyApplicantsQuery  = `SELECT COUNT(*)` + applicantsFrom + vacancyApplicantsFilter
	countEmployerApplicantsQuery = `SELECT COUNT(*)` + applicantsFrom + employerApplicantsFilter
)

type OwnerReader interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

type Pool interface {
	BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error)
}

func IsOwner(ctx context.Context, pool OwnerReader, vacancyID, employerID int64) (bool, error) {
	var exists bool
	err := pool.QueryRow(ctx, vacancyOwnerQuery, vacancyID, employerID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check owner: %w", err)
	}
	return exists, nil
}

func ListByVacancy(ctx context.Context, pool Pool, vacancyID int64, params pagination.Params) ([]models.Applicant, int64, error) {
	return list(ctx, pool, vacancyApplicantsQuery, countVacancyApplicantsQuery, vacancyID, "", params, nil)
}

func ListByEmployer(ctx context.Context, pool Pool, employerID int64, search string, params pagination.Params) ([]models.Applicant, int64, error) {
	return list(ctx, pool, employerApplicantsQuery, countEmployerApplicantsQuery, employerID, search, params, nil)
}

func ListOwnedVacancy(ctx context.Context, pool Pool, vacancyID, employerID int64, search string, params pagination.Params) ([]models.Applicant, int64, error) {
	return list(ctx, pool, vacancyApplicantsQuery, countVacancyApplicantsQuery, vacancyID, search, params, func(tx pgx.Tx) error {
		owned, err := IsOwner(ctx, tx, vacancyID, employerID)
		if err != nil {
			return err
		}
		if !owned {
			return apperrors.ErrForbidden
		}
		return nil
	})
}

func list(ctx context.Context, pool Pool, query, countQuery string, id int64, search string, params pagination.Params, authorize func(pgx.Tx) error) ([]models.Applicant, int64, error) {
	countArgs := []any{id}
	if search = strings.TrimSpace(search); search != "" {
		query += applicantsSearch
		countQuery += applicantsSearch
		countArgs = append(countArgs, search)
	}
	args := countArgs
	if params.Cursor != nil {
		query += fmt.Sprintf(" AND (a.created_at, a.application_id) < ($%d, $%d)", len(args)+1, len(args)+2)
		args = append(args, params.Cursor.CreatedAt, params.Cursor.ID)
	}
	args = append(args, params.Limit)
	query += applicantsOrder + fmt.Sprintf(" LIMIT $%d", len(args))

	var items []models.Applicant
	var total int64
	err := pgx.BeginTxFunc(ctx, pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		if authorize != nil {
			if err := authorize(tx); err != nil {
				return err
			}
		}
		if err := tx.QueryRow(ctx, countQuery, countArgs...).Scan(&total); err != nil {
			return fmt.Errorf("count applicants: %w", err)
		}
		var err error
		items, err = queryApplicants(ctx, tx, query, args...)
		return err
	})
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func queryApplicants(ctx context.Context, tx pgx.Tx, query string, args ...any) ([]models.Applicant, error) {
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("select applicants: %w", err)
	}
	defer rows.Close()

	applicants := make([]models.Applicant, 0)
	for rows.Next() {
		var app models.Applicant
		var avatarKey string
		err := rows.Scan(
			&app.Seeker.FirstName,
			&app.Seeker.LastName,
			&app.Status.Value,
			&app.CreatedAt,
			&app.Resume.ResumeTitle,
			&app.ApplicationID,
			&app.Vacancy.VacancyID,
			&app.Vacancy.VacancyTitle,
			&app.Seeker.SeekerID,
			&app.Resume.ResumeID,
			&app.CoverLetter,
			&avatarKey,
			&app.UpdatedAt,
			&app.Vacancy.VacancyVersion,
			&app.Status.StatusHistoryID,
			&app.Status.StatusComment,
			&app.Status.StatusChangedAt,
			&app.Status.StatusChangedBy,
			&app.Status.ReasonCode,
		)
		if err != nil {
			return nil, fmt.Errorf("scan applicant: %w", err)
		}
		app.AppliedAt = app.CreatedAt
		app.SetAvatarURL(avatarKey)
		applicants = append(applicants, app)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("rows iteration: %w", err)
	}

	return applicants, nil
}
