package resume

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/apperrors"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/pagination"
	dto "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/resume"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/repository/listquery"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/repository/structured"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	foreignKeyViolationCode = "23503"
	resumeSeekerFk          = "resume_seeker_fk"

	resumeDetailsColumns = `target_position, city, employment_type, work_format, work_schedule, salary_from, portfolio_url, languages`

	resumeSelectQuery = `
		SELECT resume_id, seeker_id, title, COALESCE(description, ''),
		       COALESCE(l.experience_text, ''), COALESCE(l.education_text, ''),
		       r.created_at, r.updated_at,
		       ` + resumeDetailsColumns + `
		  FROM resume AS r
		  LEFT JOIN resume_legacy_content AS l USING (resume_id)
	`

	createQuery = `
		WITH created_resume AS (
		    INSERT INTO resume (
		        seeker_id, title, description, target_position, city, employment_type,
		        work_format, work_schedule, salary_from, portfolio_url, languages
		    )
		    VALUES ($1, $2, $3, $6, NULLIF($7, ''), NULLIF($8, ''),
		            NULLIF($9, ''), NULLIF($10, ''), $11, NULLIF($12, ''), NULLIF($13, ''))
		    RETURNING resume_id, created_at, updated_at,
		           ` + resumeDetailsColumns + `
		), saved_text AS (
		    INSERT INTO resume_legacy_content (resume_id, experience_text, education_text)
		    SELECT resume_id, $4, $5
		      FROM created_resume
		)
		SELECT resume_id, created_at, updated_at,
		           ` + resumeDetailsColumns + `
		  FROM created_resume
	`

	getByIDQuery = resumeSelectQuery + `
		 WHERE r.resume_id = $1 AND r.deleted_at IS NULL
	`

	listBySeekerIDQuery = resumeSelectQuery + `
		 WHERE r.seeker_id = $1 AND r.deleted_at IS NULL
	`

	listApplicantResumesQuery = resumeSelectQuery + `
		 WHERE r.seeker_id = $1 AND r.deleted_at IS NULL
		   AND EXISTS (
		       SELECT 1 FROM application a
		       JOIN vacancy v ON a.vacancy_id = v.vacancy_id
		       JOIN application_resume_snapshot snapshot ON snapshot.application_id = a.application_id
		       WHERE snapshot.source_resume_id = r.resume_id AND v.employer_id = $2
		   )
	`

	updateQuery = `
		WITH updated_resume AS (
		    UPDATE resume
		       SET title = $1,
		           description = $2,
		           target_position = $7,
		           city = NULLIF(COALESCE($8, city), ''),
		           employment_type = NULLIF(COALESCE($9, employment_type), ''),
		           work_format = NULLIF(COALESCE($10, work_format), ''),
		           work_schedule = NULLIF(COALESCE($11, work_schedule), ''),
		           salary_from = CASE WHEN $15 THEN NULL ELSE COALESCE($12, salary_from) END,
		           portfolio_url = NULLIF(COALESCE($13, portfolio_url), ''),
		           languages = NULLIF(COALESCE($14, languages), ''),
		           updated_at = NOW()
		     WHERE resume_id = $5 AND seeker_id = $6 AND deleted_at IS NULL
		    RETURNING resume_id, seeker_id, created_at, updated_at,
		           ` + resumeDetailsColumns + `
		), saved_text AS (
		    INSERT INTO resume_legacy_content (resume_id, experience_text, education_text)
		    SELECT resume_id, $3, $4
		      FROM updated_resume
		    ON CONFLICT (resume_id) DO UPDATE
		    SET experience_text = EXCLUDED.experience_text,
		        education_text = EXCLUDED.education_text
		)
		SELECT seeker_id, created_at, updated_at,
		           ` + resumeDetailsColumns + `
		  FROM updated_resume
	`

	deleteQuery = `DELETE FROM resume WHERE resume_id = $1 AND seeker_id = $2 AND deleted_at IS NULL`
)

type PgxPool interface {
	Begin(context.Context) (pgx.Tx, error)
	BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error)
	QueryRow(context.Context, string, ...any) pgx.Row
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

type PostgresRepository struct {
	pool PgxPool
}

func NewPostgresRepository(pool PgxPool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (r *PostgresRepository) HasApplicantResume(ctx context.Context, resumeID int, employerID int) (bool, error) {
	query := `
		SELECT EXISTS(
			SELECT 1
			FROM application a
			JOIN vacancy v ON a.vacancy_id = v.vacancy_id
			JOIN application_resume_snapshot snapshot ON snapshot.application_id = a.application_id
			WHERE snapshot.source_resume_id = $1 AND v.employer_id = $2
		)
	`
	var exists bool
	err := r.pool.QueryRow(ctx, query, resumeID, employerID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check resume access: %w", err)
	}
	return exists, nil
}

func (r *PostgresRepository) Create(ctx context.Context, resume models.Resume) (models.Resume, error) {
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(
			ctx, createQuery, resume.SeekerID, resume.Title, resume.Content.Description, resume.Content.Experience, resume.Content.Education,
			resume.Preferences.TargetPosition, resume.Preferences.City, resume.Preferences.EmploymentType, resume.Preferences.WorkFormat,
			resume.Preferences.WorkSchedule, resume.Preferences.SalaryFrom, resume.Content.PortfolioURL, resume.Content.Languages,
		).Scan(
			&resume.ID, &resume.CreatedAt, &resume.UpdatedAt,
			&resume.Preferences.TargetPosition, &resume.Preferences.City, &resume.Preferences.EmploymentType, &resume.Preferences.WorkFormat,
			&resume.Preferences.WorkSchedule, &resume.Preferences.SalaryFrom, &resume.Content.PortfolioURL, &resume.Content.Languages,
		)

		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) {
				if pgErr.Code == foreignKeyViolationCode &&
					pgErr.ConstraintName == resumeSeekerFk {
					return apperrors.ErrNotFound
				}
			}
			return fmt.Errorf("insert resume: %w", err)
		}
		if err := structured.Resume.Replace(ctx, tx, resume.ID, resume.Career); err != nil {
			return err
		}
		return structured.Resume.Load(ctx, tx, map[int64]*models.CareerDetails{int64(resume.ID): &resume.Career})
	})
	if err != nil {
		return models.Resume{}, err
	}
	return resume, nil
}

func (r *PostgresRepository) GetByID(ctx context.Context, id int) (models.Resume, error) {
	var res models.Resume
	err := structured.ReadTransaction(ctx, r.pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, getByIDQuery, id).
			Scan(
				&res.ID, &res.SeekerID, &res.Title, &res.Content.Description, &res.Content.Experience, &res.Content.Education, &res.CreatedAt, &res.UpdatedAt,
				&res.Preferences.TargetPosition, &res.Preferences.City, &res.Preferences.EmploymentType, &res.Preferences.WorkFormat,
				&res.Preferences.WorkSchedule, &res.Preferences.SalaryFrom, &res.Content.PortfolioURL, &res.Content.Languages,
			)

		if errors.Is(err, pgx.ErrNoRows) {
			return apperrors.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("select resume: %w", err)
		}
		return structured.Resume.Load(ctx, tx, map[int64]*models.CareerDetails{int64(res.ID): &res.Career})
	})
	if err != nil {
		return models.Resume{}, err
	}
	return res, nil
}

func (r *PostgresRepository) ListBySeekerID(ctx context.Context, seekerID int, filters dto.ListFilters) ([]models.Resume, error) {
	return r.list(ctx, listBySeekerIDQuery, filters, seekerID)
}

func (r *PostgresRepository) ListApplicantResumes(ctx context.Context, seekerID, employerID int, filters dto.ListFilters) ([]models.Resume, error) {
	return r.list(ctx, listApplicantResumesQuery, filters, seekerID, employerID)
}

func (r *PostgresRepository) list(ctx context.Context, query string, filters dto.ListFilters, args ...any) ([]models.Resume, error) {
	filter := listquery.Filter{Args: args}
	if search := strings.TrimSpace(filters.Query); search != "" {
		filter.Add(`(strpos(lower(r.title), lower($%[1]d)) > 0
			OR strpos(lower(r.target_position), lower($%[1]d)) > 0)`, search)
	}
	if filters.Days > 0 {
		filter.Add("r.updated_at >= NOW() - ($%d::int * INTERVAL '1 day')", filters.Days)
	}
	order := " ORDER BY r.created_at DESC, r.resume_id DESC"
	if filters.Sort == pagination.SortOldest {
		order = " ORDER BY r.created_at ASC, r.resume_id ASC"
	}
	resumes := make([]models.Resume, 0)
	err := structured.ReadTransaction(ctx, r.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, query+filter.SQL+order, filter.Args...)
		if err != nil {
			return fmt.Errorf("select resumes: %w", err)
		}
		defer rows.Close()

		for rows.Next() {
			var res models.Resume
			err := rows.Scan(
				&res.ID, &res.SeekerID, &res.Title, &res.Content.Description, &res.Content.Experience, &res.Content.Education, &res.CreatedAt, &res.UpdatedAt,
				&res.Preferences.TargetPosition, &res.Preferences.City, &res.Preferences.EmploymentType, &res.Preferences.WorkFormat,
				&res.Preferences.WorkSchedule, &res.Preferences.SalaryFrom, &res.Content.PortfolioURL, &res.Content.Languages,
			)
			if err != nil {
				return fmt.Errorf("scan resume: %w", err)
			}
			resumes = append(resumes, res)
		}

		if err := rows.Err(); err != nil {
			return fmt.Errorf("rows iteration error: %w", err)
		}

		rows.Close()
		targets := make(map[int64]*models.CareerDetails, len(resumes))
		for i := range resumes {
			targets[int64(resumes[i].ID)] = &resumes[i].Career
		}
		return structured.Resume.Load(ctx, tx, targets)
	})
	if err != nil {
		return nil, err
	}
	return resumes, nil
}

const getOwnerIDQuery = `
	SELECT seeker_id
	  FROM resume
	 WHERE resume_id = $1 AND deleted_at IS NULL
`

func (r *PostgresRepository) GetOwnerID(ctx context.Context, id int) (int, error) {
	var ownerID int
	err := r.pool.QueryRow(ctx, getOwnerIDQuery, id).Scan(&ownerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, apperrors.ErrNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("get resume owner: %w", err)
	}
	return ownerID, nil
}

func (r *PostgresRepository) Update(ctx context.Context, input dto.UpdateInput, seekerID int) (models.Resume, error) {
	resume := input.Resume
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(
			ctx, updateQuery, resume.Title, resume.Content.Description, resume.Content.Experience, resume.Content.Education, resume.ID, seekerID,
			resume.Preferences.TargetPosition, resume.Preferences.City, resume.Preferences.EmploymentType, resume.Preferences.WorkFormat,
			resume.Preferences.WorkSchedule, resume.Preferences.SalaryFrom, resume.Content.PortfolioURL, resume.Content.Languages, input.ClearSalaryFrom,
		).Scan(
			&resume.SeekerID, &resume.CreatedAt, &resume.UpdatedAt,
			&resume.Preferences.TargetPosition, &resume.Preferences.City, &resume.Preferences.EmploymentType, &resume.Preferences.WorkFormat,
			&resume.Preferences.WorkSchedule, &resume.Preferences.SalaryFrom, &resume.Content.PortfolioURL, &resume.Content.Languages,
		)

		if errors.Is(err, pgx.ErrNoRows) {
			return apperrors.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("update resume: %w", err)
		}
		if err := structured.Resume.Replace(ctx, tx, resume.ID, resume.Career); err != nil {
			return err
		}
		return structured.Resume.Load(ctx, tx, map[int64]*models.CareerDetails{int64(resume.ID): &resume.Career})
	})
	if err != nil {
		return models.Resume{}, err
	}
	return resume, nil
}

func (r *PostgresRepository) Delete(ctx context.Context, id int, seekerID int) error {
	tag, err := r.pool.Exec(ctx, deleteQuery, id, seekerID)
	if err != nil {
		return fmt.Errorf("delete resume: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return apperrors.ErrNoContent
	}
	return nil
}

func (r *PostgresRepository) GetForPDF(ctx context.Context, id int) (dto.ResumeData, int, error) {
	var data dto.ResumeData
	var seekerID int
	var salaryFrom pgtype.Int8

	err := structured.ReadTransaction(ctx, r.pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
            SELECT
                r.seeker_id,
                COALESCE(sp.first_name, ''),
                COALESCE(sp.last_name, ''),
                COALESCE(sp.phone, ''),
                COALESCE(NULLIF(sp.contact_email, ''), u.email, ''),
                COALESCE(sp.messenger, ''),
                COALESCE(sp.about, ''),

                COALESCE(r.title, ''),
                COALESCE(r.description, ''),
                COALESCE(lc.experience_text, ''),
                COALESCE(lc.education_text, ''),
                COALESCE(r.target_position, ''),
                COALESCE(NULLIF(r.city, ''), sp.city, ''),
                COALESCE(r.employment_type, ''),
                COALESCE(r.work_format, ''),
                COALESCE(r.work_schedule, ''),
                COALESCE(r.languages, ''),
                COALESCE(r.portfolio_url, ''),
                r.salary_from
            FROM resume r
            LEFT JOIN seeker_profile sp ON sp.user_id = r.seeker_id
            LEFT JOIN app_user u ON u.user_id = r.seeker_id
            LEFT JOIN resume_legacy_content lc ON lc.resume_id = r.resume_id
            WHERE r.resume_id = $1
              AND r.deleted_at IS NULL
        `, id).Scan(
			&seekerID,
			&data.FirstName,
			&data.LastName,
			&data.Phone,
			&data.Email,
			&data.Messenger,
			&data.About,

			&data.Title,
			&data.Description,
			&data.Experience,
			&data.Education,
			&data.TargetPosition,
			&data.City,
			&data.EmploymentType,
			&data.WorkFormat,
			&data.WorkSchedule,
			&data.Languages,
			&data.PortfolioURL,
			&salaryFrom,
		)

		if errors.Is(err, pgx.ErrNoRows) {
			return apperrors.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("select resume for PDF: %w", err)
		}

		if salaryFrom.Valid {
			value := salaryFrom.Int64
			data.SalaryFrom = &value
		}

		data.ExperienceItems = make([]dto.ExperienceItem, 0)
		data.EducationItems = make([]dto.EducationItem, 0)
		data.Skills = make([]dto.Skill, 0)
		data.Projects = make([]dto.Project, 0)

		if err := loadResumeExperience(ctx, tx, id, &data); err != nil {
			return fmt.Errorf("load resume experience: %w", err)
		}

		if err := loadResumeEducation(ctx, tx, id, &data); err != nil {
			return fmt.Errorf("load resume education: %w", err)
		}

		if err := loadResumeSkills(ctx, tx, id, &data); err != nil {
			return fmt.Errorf("load resume skills: %w", err)
		}

		if err := loadResumeProjects(ctx, tx, id, &data); err != nil {
			return fmt.Errorf("load resume projects: %w", err)
		}

		return nil
	})

	if err != nil {
		return dto.ResumeData{}, 0, err
	}

	return data, seekerID, nil
}

func loadResumeExperience(ctx context.Context, tx pgx.Tx, resumeID int, data *dto.ResumeData) error {
	rows, err := tx.Query(ctx, `
        SELECT
            COALESCE(company_name, ''),
            COALESCE(position_title, ''),
            COALESCE(started_on::text, ''),
            ended_on::text,
            is_current,
            COALESCE(achievements, '')
        FROM resume_experience
        WHERE resume_id = $1
        ORDER BY "position" NULLS LAST, experience_id
    `, resumeID)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var item dto.ExperienceItem
		var endedOn pgtype.Text

		if err := rows.Scan(
			&item.CompanyName,
			&item.PositionTitle,
			&item.StartedOn,
			&endedOn,
			&item.IsCurrent,
			&item.Achievements,
		); err != nil {
			return err
		}

		if endedOn.Valid {
			value := endedOn.String
			item.EndedOn = &value
		}

		data.ExperienceItems = append(data.ExperienceItems, item)
	}

	return rows.Err()
}

func loadResumeEducation(ctx context.Context, tx pgx.Tx, resumeID int, data *dto.ResumeData) error {
	rows, err := tx.Query(ctx, `
        SELECT
            COALESCE(record_type, ''),
            COALESCE(institution, ''),
            completion_year,
            COALESCE(specialization, '')
        FROM resume_education
        WHERE resume_id = $1
        ORDER BY "position" NULLS LAST, education_id
    `, resumeID)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var item dto.EducationItem
		var completionYear pgtype.Int4

		if err := rows.Scan(
			&item.RecordType,
			&item.Institution,
			&completionYear,
			&item.Specialization,
		); err != nil {
			return err
		}

		if completionYear.Valid {
			value := int(completionYear.Int32)
			item.CompletionYear = &value
		}

		data.EducationItems = append(data.EducationItems, item)
	}

	return rows.Err()
}

func loadResumeSkills(ctx context.Context, tx pgx.Tx, resumeID int, data *dto.ResumeData) error {
	rows, err := tx.Query(ctx, `
        SELECT COALESCE(name, '')
        FROM resume_skill
        WHERE resume_id = $1
        ORDER BY "position" NULLS LAST, skill_id
    `, resumeID)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var item dto.Skill

		if err := rows.Scan(&item.Name); err != nil {
			return err
		}

		data.Skills = append(data.Skills, item)
	}

	return rows.Err()
}

func loadResumeProjects(ctx context.Context, tx pgx.Tx, resumeID int, data *dto.ResumeData) error {
	rows, err := tx.Query(ctx, `
        SELECT
            COALESCE(title, ''),
            COALESCE(url, ''),
            COALESCE(description, '')
        FROM resume_project
        WHERE resume_id = $1
        ORDER BY "position" NULLS LAST, project_id
    `, resumeID)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var item dto.Project

		if err := rows.Scan(
			&item.Title,
			&item.URL,
			&item.Description,
		); err != nil {
			return err
		}

		data.Projects = append(data.Projects, item)
	}

	return rows.Err()
}
