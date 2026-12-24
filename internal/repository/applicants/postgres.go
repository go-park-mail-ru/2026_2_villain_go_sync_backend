package applicants

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/apperrors"
	dto "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/application"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/pagination"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/repository/applicationhistory"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/repository/structured"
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

	applicantsSelectFields = `
		SELECT COALESCE(sp.first_name, ''), COALESCE(sp.last_name, ''),
		       COALESCE(latest_status.status, 'created'),
		       a.created_at, snapshot.title, a.application_id, a.vacancy_id, vh.title,
		       a.seeker_id, snapshot.source_resume_id, a.cover_letter,
		       COALESCE(sp.avatar_key, ''), a.updated_at, a.vacancy_version,
		       latest_status.status_history_id, latest_status.comment, latest_status.changed_at,
		       latest_status.changed_by, latest_status.reason_code,
		       snapshot.captured_at, COALESCE(snapshot.description, ''),
		       COALESCE(snapshot.legacy_experience_text, ''), COALESCE(snapshot.legacy_education_text, ''),
		       snapshot.portfolio_url, snapshot.languages, snapshot.target_position, snapshot.city,
snapshot.employment_type, snapshot.work_format,
snapshot.work_schedule, snapshot.salary_from
`

	applicantsSelectQuery = applicantsSelectFields + applicantsFrom + `
        LEFT JOIN (
		      SELECT DISTINCT ON (application_id)
		             application_id, status_history_id, status, comment, changed_at, changed_by, reason_code
		        FROM application_status_history
		       ORDER BY application_id, changed_at DESC, status_history_id DESC
		  ) AS latest_status ON latest_status.application_id = a.application_id
	`
	applicantsFilters = `
 AND ($2::text = '' OR (
		   strpos(lower(COALESCE(sp.first_name, '')), lower($2)) > 0
		OR strpos(lower(COALESCE(sp.last_name, '')), lower($2)) > 0
		OR strpos(lower(concat_ws(' ', sp.first_name, sp.last_name)), lower($2)) > 0
		OR strpos(lower(vh.title), lower($2)) > 0
		OR strpos(lower(snapshot.title), lower($2)) > 0
		OR strpos(lower(COALESCE(snapshot.target_position, '')), lower($2)) > 0
	))
	AND ($3::bigint IS NULL OR a.vacancy_id = $3)
	AND ($4::timestamptz IS NULL OR a.created_at >= $4)
	AND ($5::timestamptz IS NULL OR a.created_at < $5)
	`
	vacancyApplicantsFilter      = ` WHERE a.vacancy_id = $1`
	employerApplicantsFilter     = ` WHERE v.employer_id = $1`
	vacancyApplicantsQuery       = applicantsSelectQuery + vacancyApplicantsFilter + applicantsFilters
	employerApplicantsQuery      = applicantsSelectQuery + employerApplicantsFilter + applicantsFilters
	countVacancyApplicantsQuery  = `SELECT COUNT(*)` + applicantsFrom + vacancyApplicantsFilter + applicantsFilters
	countEmployerApplicantsQuery = `SELECT COUNT(*)` + applicantsFrom + employerApplicantsFilter + applicantsFilters
	pageAsc                      = ` AND ($6::timestamptz IS NULL OR (a.created_at, a.application_id) > ($6, $7::bigint))
		ORDER BY a.created_at ASC, a.application_id ASC LIMIT $8`
	pageDesc = ` AND ($6::timestamptz IS NULL OR (a.created_at, a.application_id) < ($6, $7::bigint))
		ORDER BY a.created_at DESC, a.application_id DESC LIMIT $8`

	countEmployerApplicantsNoSearchQuery = `
    SELECT COUNT(*)
    FROM application a
    JOIN vacancy v ON v.vacancy_id = a.vacancy_id
    WHERE v.employer_id = $1
        AND $2::text = ''
        AND ($3::bigint IS NULL OR a.vacancy_id = $3)
        AND ($4::timestamptz IS NULL OR a.created_at >= $4)
        AND ($5::timestamptz IS NULL OR a.created_at < $5)
`
	employerApplicantsNoSearchPage = `
    WITH page AS MATERIALIZED (
        SELECT a.application_id
        FROM application AS a
        JOIN vacancy AS v ON v.vacancy_id = a.vacancy_id
        WHERE v.employer_id = $1
            AND $2::text = ''
            AND ($3::bigint IS NULL OR a.vacancy_id = $3)
            AND ($4::timestamptz IS NULL OR a.created_at >= $4)
            AND ($5::timestamptz IS NULL OR a.created_at < $5)
`

	employerApplicantsPageDetails = `)
` + applicantsSelectFields + applicantsFrom + `
    JOIN page AS p ON p.application_id = a.application_id
    LEFT JOIN LATERAL (
        SELECT h.status_history_id,
               h.status,
               h.comment,
               h.changed_at,
               h.changed_by,
               h.reason_code
        FROM application_status_history h
        WHERE h.application_id = a.application_id
        ORDER BY h.changed_at DESC, h.status_history_id DESC
        LIMIT 1
    ) AS latest_status ON true
`
)

type Pool interface {
	BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error)
}

func isOwner(ctx context.Context, pool pgx.Tx, vacancyID, employerID int64) (bool, error) {
	var exists bool
	err := pool.QueryRow(ctx, vacancyOwnerQuery, vacancyID, employerID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check owner: %w", err)
	}
	return exists, nil
}

func ListEmployerApplicants(
	ctx context.Context,
	pool Pool,
	employerID int64,
	search string,
	params pagination.Params,
	filters dto.ApplicantFilters,
) ([]models.Applicant, int64, error) {
	countQuery := countEmployerApplicantsQuery

	if strings.TrimSpace(search) == "" {
		countQuery = countEmployerApplicantsNoSearchQuery
	}

	return list(
		ctx,
		pool,
		employerApplicantsQuery,
		countQuery,
		employerID,
		search,
		params,
		filters,
		nil,
	)
}

func ListOwnedVacancy(ctx context.Context, pool Pool, vacancyID, employerID int64, search string, params pagination.Params, filters dto.ApplicantFilters) ([]models.Applicant, int64, error) {
	return list(ctx, pool, vacancyApplicantsQuery, countVacancyApplicantsQuery, vacancyID, search, params, filters, func(tx pgx.Tx) error {
		owned, err := isOwner(ctx, tx, vacancyID, employerID)
		if err != nil {
			return err
		}
		if !owned {
			return apperrors.ErrForbidden
		}
		return nil
	})
}

func list(ctx context.Context, pool Pool, query, countQuery string, id int64, search string, params pagination.Params, filters dto.ApplicantFilters, authorize func(pgx.Tx) error) ([]models.Applicant, int64, error) {
	var appliedBefore *time.Time
	if filters.AppliedTo != nil {
		nextDay := filters.AppliedTo.AddDate(0, 0, 1)
		appliedBefore = &nextDay
	}
	args := []any{id, strings.TrimSpace(search), filters.VacancyID, filters.AppliedFrom, appliedBefore}
	pageSQL := pageAsc
	outerOrder := " ORDER BY a.created_at ASC, a.application_id ASC"

	if params.Descending(true) {
		pageSQL = pageDesc
		outerOrder = " ORDER BY a.created_at DESC, a.application_id DESC"
	}

	finalQuery := query + pageSQL

	if countQuery == countEmployerApplicantsNoSearchQuery {
		finalQuery = employerApplicantsNoSearchPage +
			pageSQL +
			employerApplicantsPageDetails +
			outerOrder
	}
	var cursorTime, cursorID any
	if params.Cursor != nil {
		cursorTime, cursorID = params.Cursor.CreatedAt, params.Cursor.ID
	}

	var items []models.Applicant
	var total int64
	err := pgx.BeginTxFunc(ctx, pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		if authorize != nil {
			if err := authorize(tx); err != nil {
				return err
			}
		}
		if err := tx.QueryRow(ctx, countQuery, args...).Scan(&total); err != nil {
			return fmt.Errorf("count applicants: %w", err)
		}
		var err error
		items, err = queryApplicants(ctx, tx, finalQuery,
			append(args, cursorTime, cursorID, params.Limit)...)
		if err != nil {
			return err
		}
		ids := make([]int64, len(items))
		targets := make(map[int64]*models.CareerDetails, len(items))
		for i, item := range items {
			ids[i] = item.ApplicationID
			targets[item.ApplicationID] = &item.Resume.Snapshot.Career
		}
		history, err := applicationhistory.Load(ctx, tx, ids)
		if err != nil {
			return err
		}
		for i, item := range items {
			items[i].StatusHistory = applicationhistory.WithInitial(history[item.ApplicationID], item.CreatedAt)
		}
		return structured.LoadApplicationSnapshotCareer(ctx, tx, targets)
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
		var snapshot models.ResumeSnapshot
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
			&snapshot.CapturedAt,
			&snapshot.Content.Description,
			&snapshot.Content.Experience,
			&snapshot.Content.Education,
			&snapshot.Content.PortfolioURL,
			&snapshot.Content.Languages,
			&snapshot.Preferences.TargetPosition,
			&snapshot.Preferences.City,
			&snapshot.Preferences.EmploymentType,
			&snapshot.Preferences.WorkFormat,
			&snapshot.Preferences.WorkSchedule,
			&snapshot.Preferences.SalaryFrom,
		)
		if err != nil {
			return nil, fmt.Errorf("scan applicant: %w", err)
		}
		app.Resume.Snapshot = &snapshot
		app.AppliedAt = app.CreatedAt
		app.SetAvatarURL(avatarKey)
		applicants = append(applicants, app)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("rows iteration: %w", err)
	}

	return applicants, nil
}
