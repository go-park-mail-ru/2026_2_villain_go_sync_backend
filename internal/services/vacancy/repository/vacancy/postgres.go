package vacancy

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/apperrors"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/pagination"
	dto "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/vacancy"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/repository/listquery"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const (
	foreignKeyViolationCode = "23503"
	vacancyCategoryFK       = "vacancy_category_category_fk"
)

type PgxPool interface {
	Begin(ctx context.Context) (pgx.Tx, error)
	BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

type PostgresRepository struct {
	pool PgxPool
}

const (
	insertVacancyQuery = "INSERT INTO vacancy (employer_id) VALUES ($1) RETURNING vacancy_id, created_at, updated_at, to_char(apply_until, 'YYYY-MM-DD')"

	vacancyDetailsColumns = `offer, experience_level, employment_type,
			work_format, work_schedule, work_hours, city, office_address`

	insertVacancyHistoryQuery = `
		INSERT INTO vacancy_history (
		    vacancy_id, version, title, description, salary_from, salary_to, currency,
		    responsibilities, requirements, ` + vacancyDetailsColumns + `
		)
		VALUES ($1, 1, $2, $3, $4, $5, $6, NULLIF($7, ''), NULLIF($8, ''),
		        NULLIF($9, ''), NULLIF($10, ''), NULLIF($11, ''), NULLIF($12, ''),
		        NULLIF($13, ''), NULLIF($14, ''), NULLIF($15, ''), NULLIF($16, ''))
		RETURNING changed_at, ` + vacancyDetailsColumns

	insertVacancyCategoriesQuery = `INSERT INTO vacancy_category (vacancy_id, category_id)
             SELECT $1, unnest($2::bigint[])`

	companyDetailsQuery = `
    SELECT company_name, COALESCE(logo_key, '')
    FROM employer_profile
    WHERE user_id = $1`

	lockVacancyQuery = `SELECT employer_id FROM vacancy
		WHERE vacancy_id = $1
		FOR UPDATE`

	currentVacancyVersionQuery = `SELECT COALESCE(MAX(version), 0)
         FROM vacancy_history
         WHERE vacancy_id = $1`

	updateVacancyHistoryQuery = `WITH new_version AS (
		    INSERT INTO vacancy_history (
		        vacancy_id, version, title, description, salary_from, salary_to, currency,
		        responsibilities, requirements, ` + vacancyDetailsColumns + `
		    )
		    SELECT $1, $2, $3, $4, $5, $6, $7, NULLIF($8, ''), NULLIF($9, ''),
		           NULLIF(COALESCE($10, offer), ''), NULLIF(COALESCE($11, experience_level), ''),
		           NULLIF(COALESCE($12, employment_type), ''), NULLIF(COALESCE($13, work_format), ''),
		           NULLIF(COALESCE($14, work_schedule), ''), NULLIF(COALESCE($15, work_hours), ''),
		           NULLIF(COALESCE($16, city), ''), NULLIF(COALESCE($17, office_address), '')
		      FROM vacancy_history
		     WHERE vacancy_id = $1 AND version = $2 - 1
		    RETURNING vacancy_id, version, changed_at, ` + vacancyDetailsColumns + `
		), copied_skills AS (
		    INSERT INTO vacancy_version_skill (vacancy_id, version, name, position)
		    SELECT n.vacancy_id, n.version, s.name, s.position
		      FROM new_version AS n
		      JOIN vacancy_version_skill AS s
		        ON s.vacancy_id = n.vacancy_id AND s.version = n.version - 1
		)
		SELECT changed_at, ` + vacancyDetailsColumns + `
		  FROM new_version`

	deleteVacancyCategoriesQuery = `DELETE FROM vacancy_category WHERE vacancy_id = $1`

	deleteVacancyQuery = `DELETE FROM vacancy
		 WHERE vacancy_id = $1 AND employer_id = $2`
)

func NewPostgresRepository(pool PgxPool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

const vacancyCategoriesArray = `ARRAY(
            SELECT c.name
            FROM vacancy_category vc
            JOIN category c ON c.category_id = vc.category_id
            WHERE vc.vacancy_id = v.vacancy_id
            ORDER BY c.name
        )`

const selectVacancyCategoriesQuery = `SELECT ` + vacancyCategoriesArray + `
    FROM vacancy v
    WHERE v.vacancy_id = $1`

const vacancySelectQuery = `
    SELECT
        v.vacancy_id,
        vh.version,
        v.employer_id,
        ep.company_name,
        vh.title,
        COALESCE(vh.description, ''),
        vh.salary_from,
        vh.salary_to,
        vh.currency,
        v.created_at,
        COALESCE(ep.logo_key, ''),
        COALESCE(vh.responsibilities, ''),
        COALESCE(vh.requirements, ''),
        v.updated_at,
        vh.changed_at,
        to_char(v.apply_until, 'YYYY-MM-DD'),
        vh.offer,
        vh.experience_level,
        vh.employment_type,
        vh.work_format,
        vh.work_schedule,
        vh.work_hours,
        vh.city,
        vh.office_address,
        ` + vacancyCategoriesArray + ` AS categories
` + vacancyListFrom

const vacancyListFrom = `
    FROM vacancy v
    JOIN vacancy_history vh ON v.vacancy_id = vh.vacancy_id
    JOIN employer_profile ep ON ep.user_id = v.employer_id
    WHERE vh.version = (
        SELECT MAX(version)
        FROM vacancy_history
        WHERE vacancy_id = v.vacancy_id
    )
`

func scanVacancy(row pgx.Row) (models.Vacancy, error) {
	var vacancy models.Vacancy
	var logoKey string

	err := row.Scan(
		&vacancy.ID,
		&vacancy.Version,
		&vacancy.Company.EmployerID,
		&vacancy.Company.Name,
		&vacancy.Title,
		&vacancy.Content.Description,
		&vacancy.Salary.SalaryFrom,
		&vacancy.Salary.SalaryTo,
		&vacancy.Salary.Currency,
		&vacancy.CreatedAt,
		&logoKey,
		&vacancy.Content.Responsibilities,
		&vacancy.Requirements.Description,
		&vacancy.UpdatedAt,
		&vacancy.ChangedAt,
		&vacancy.ApplyUntil,
		&vacancy.Conditions.Offer,
		&vacancy.Requirements.ExperienceLevel,
		&vacancy.Conditions.EmploymentType,
		&vacancy.Conditions.WorkFormat,
		&vacancy.Conditions.WorkSchedule,
		&vacancy.Conditions.WorkHours,
		&vacancy.Location.City,
		&vacancy.Location.OfficeAddress,
		&vacancy.Categories,
	)
	if err != nil {
		return models.Vacancy{}, err
	}

	vacancy.SetLogoURL(logoKey)
	return vacancy, nil
}

func (r *PostgresRepository) Create(ctx context.Context, vacancy models.Vacancy, categoryIDs []int64) (models.Vacancy, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return models.Vacancy{}, err
	}

	defer tx.Rollback(ctx)

	err = tx.QueryRow(
		ctx,
		insertVacancyQuery,
		vacancy.Company.EmployerID,
	).Scan(&vacancy.ID, &vacancy.CreatedAt, &vacancy.UpdatedAt, &vacancy.ApplyUntil)
	if err != nil {
		return models.Vacancy{}, err
	}

	err = tx.QueryRow(
		ctx,
		insertVacancyHistoryQuery,
		vacancy.ID, vacancy.Title, vacancy.Content.Description, vacancy.Salary.SalaryFrom, vacancy.Salary.SalaryTo, vacancy.Salary.Currency,
		strings.TrimSpace(vacancy.Content.Responsibilities), strings.TrimSpace(vacancy.Requirements.Description),
		vacancy.Conditions.Offer, vacancy.Requirements.ExperienceLevel, vacancy.Conditions.EmploymentType, vacancy.Conditions.WorkFormat,
		vacancy.Conditions.WorkSchedule, vacancy.Conditions.WorkHours, vacancy.Location.City, vacancy.Location.OfficeAddress,
	).Scan(
		&vacancy.ChangedAt, &vacancy.Conditions.Offer, &vacancy.Requirements.ExperienceLevel, &vacancy.Conditions.EmploymentType, &vacancy.Conditions.WorkFormat,
		&vacancy.Conditions.WorkSchedule, &vacancy.Conditions.WorkHours, &vacancy.Location.City, &vacancy.Location.OfficeAddress,
	)
	if err != nil {
		return models.Vacancy{}, err
	}
	vacancy.Version = 1

	if len(categoryIDs) > 0 {
		_, err = tx.Exec(
			ctx,
			insertVacancyCategoriesQuery,
			vacancy.ID, categoryIDs,
		)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) &&
				pgErr.Code == foreignKeyViolationCode &&
				pgErr.ConstraintName == vacancyCategoryFK {
				return models.Vacancy{}, apperrors.ErrCategoryNotFound
			}
			return models.Vacancy{}, err
		}
	}

	var logoKey string

	err = tx.QueryRow(ctx, companyDetailsQuery, vacancy.Company.EmployerID).
		Scan(&vacancy.Company.Name, &logoKey)
	if err != nil {
		return models.Vacancy{}, fmt.Errorf("get company name: %w", err)
	}

	vacancy.SetLogoURL(logoKey)

	if err := tx.QueryRow(ctx, selectVacancyCategoriesQuery, vacancy.ID).Scan(&vacancy.Categories); err != nil {
		return models.Vacancy{}, fmt.Errorf("get vacancy categories: %w", err)
	}

	err = tx.Commit(ctx)
	if err != nil {
		return models.Vacancy{}, err
	}
	return vacancy, nil
}

func (r *PostgresRepository) ListVacancies(
	ctx context.Context, params pagination.Params, search string, filters dto.CatalogFilters,
) ([]models.Vacancy, int64, error) {
	filter := listquery.Filter{SQL: `
		AND ($1 = ''
			OR strpos(lower(vh.title), lower($1)) > 0
			OR strpos(lower(ep.company_name), lower($1)) > 0)`, Args: []any{strings.TrimSpace(search)}}
	if len(filters.CategoryNames) > 0 {
		filter.Add(`EXISTS (SELECT 1 FROM vacancy_category vc JOIN category c USING (category_id)
			WHERE vc.vacancy_id = v.vacancy_id AND (
			    vc.category_id = ANY($%d::bigint[]) OR EXISTS (
			        SELECT 1 FROM unnest($%d::text[]) AS names(name)
			        WHERE lower(names.name) = lower(c.name)
			    )
			))`, filters.CategoryIDs, filters.CategoryNames)
	} else if len(filters.CategoryIDs) > 0 {
		filter.Add(`EXISTS (SELECT 1 FROM vacancy_category vc
			WHERE vc.vacancy_id = v.vacancy_id AND vc.category_id = ANY($%d::bigint[]))`, filters.CategoryIDs)
	}
	if filters.EmployerID > 0 {
		filter.Add("v.employer_id = $%d", filters.EmployerID)
	}
	for _, group := range []struct {
		column string
		values []string
	}{
		{"vh.work_format", filters.WorkFormats}, {"vh.employment_type", filters.EmploymentTypes},
		{"vh.work_schedule", filters.WorkSchedules}, {"vh.experience_level", filters.Experience},
	} {
		if len(group.values) != 0 {
			filter.Add(group.column+" = ANY($%d::text[])", group.values)
		}
	}
	if len(filters.Cities) > 0 {
		filter.Add(`EXISTS (SELECT 1 FROM unnest($%d::text[]) AS city(name)
			WHERE lower(btrim(city.name)) = lower(btrim(vh.city)))`, filters.Cities)
	}
	currency := filters.Currency
	if currency == "" && (filters.SalaryFrom != nil || filters.SalaryTo != nil) {
		currency = models.CurrencyRUB
	}
	if currency != "" {
		filter.Add("vh.currency = $%d", string(currency))
	}
	if filters.SalaryFrom != nil {
		filter.Add("COALESCE(vh.salary_to, vh.salary_from) >= $%d::double precision::numeric", *filters.SalaryFrom)
	}
	if filters.SalaryTo != nil {
		filter.Add("COALESCE(vh.salary_from, vh.salary_to) <= $%d::double precision::numeric", *filters.SalaryTo)
	}
	return r.listVacancies(ctx, params, filter)
}

func scanVacancies(rows pgx.Rows) ([]models.Vacancy, error) {
	defer rows.Close()

	vacancies := make([]models.Vacancy, 0)

	for rows.Next() {
		vacancy, err := scanVacancy(rows)
		if err != nil {
			return nil, err
		}

		vacancies = append(vacancies, vacancy)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return vacancies, nil
}

func (r *PostgresRepository) GetByID(ctx context.Context, id int64) (models.Vacancy, error) {
	const query = vacancySelectQuery + "\nAND v.vacancy_id = $1"
	row := r.pool.QueryRow(ctx, query, id)

	vacancy, err := scanVacancy(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return models.Vacancy{}, apperrors.ErrNotFound
	}

	if err != nil {
		return models.Vacancy{}, err
	}

	return vacancy, nil
}

func (r *PostgresRepository) ListByEmployer(ctx context.Context, employerID int64, params pagination.Params, filters dto.EmployerFilters) ([]models.Vacancy, int64, error) {
	filter := listquery.Filter{SQL: " AND v.employer_id = $1", Args: []any{employerID}}
	if search := strings.TrimSpace(filters.Query); search != "" {
		filter.Add("strpos(lower(vh.title), lower($%d)) > 0", search)
	}
	if len(filters.Applications) > 0 {
		filter.Add(`EXISTS (
			SELECT 1 FROM unnest($%d::text[]) AS state(name)
			WHERE (state.name = 'none' AND NOT EXISTS (SELECT 1 FROM application a WHERE a.vacancy_id = v.vacancy_id))
			   OR (state.name = 'new' AND EXISTS (
			       SELECT 1 FROM application a
			       LEFT JOIN LATERAL (
			           SELECT h.status FROM application_status_history h WHERE h.application_id = a.application_id
			           ORDER BY h.changed_at DESC, h.status_history_id DESC LIMIT 1
			       ) latest ON TRUE
			       WHERE a.vacancy_id = v.vacancy_id AND COALESCE(latest.status, 'created') = 'created'
			   ))
		)`, filters.Applications)
	}
	if len(filters.Deadline) > 0 {
		filter.Add(`EXISTS (
			SELECT 1 FROM unnest($%d::text[]) AS deadline(name)
			WHERE (deadline.name = 'none' AND v.apply_until IS NULL)
			   OR (deadline.name = 'soon' AND v.apply_until BETWEEN CURRENT_DATE AND CURRENT_DATE + 7)
		)`, filters.Deadline)
	}
	return r.listVacancies(ctx, params, filter)
}

func (r *PostgresRepository) listVacancies(ctx context.Context, params pagination.Params, filter listquery.Filter) ([]models.Vacancy, int64, error) {
	pageSQL, args := filter.Page(params, "v.created_at", "v.vacancy_id", false)
	var vacancies []models.Vacancy
	var total int64
	err := pgx.BeginTxFunc(ctx, r.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, "SELECT COUNT(*)"+vacancyListFrom+filter.SQL, filter.Args...).Scan(&total); err != nil {
			return fmt.Errorf("count vacancies: %w", err)
		}
		rows, err := tx.Query(ctx, vacancySelectQuery+pageSQL, args...)
		if err != nil {
			return fmt.Errorf("list vacancies: %w", err)
		}
		vacancies, err = scanVacancies(rows)
		return err
	})
	if err != nil {
		return nil, 0, err
	}
	return vacancies, total, nil
}

func (r *PostgresRepository) Update(ctx context.Context, vacancy models.Vacancy, categoryIDs *[]int64) (models.Vacancy, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return models.Vacancy{}, err
	}

	defer tx.Rollback(ctx)

	var employerID int64

	err = tx.QueryRow(
		ctx,
		lockVacancyQuery,
		vacancy.ID,
	).Scan(&employerID)

	if errors.Is(err, pgx.ErrNoRows) {
		return models.Vacancy{}, apperrors.ErrNotFound
	}

	if err != nil {
		return models.Vacancy{}, err
	}

	if employerID != vacancy.Company.EmployerID {
		return models.Vacancy{}, apperrors.ErrForbidden
	}

	var currentVersion int

	err = tx.QueryRow(ctx,
		currentVacancyVersionQuery,
		vacancy.ID,
	).Scan(&currentVersion)
	if err != nil {
		return models.Vacancy{}, err
	}

	if vacancy.Version != currentVersion {
		return models.Vacancy{}, apperrors.ErrConflict
	}
	//TODO: полноценную защиту от устаревшего состояния на клиенте сделать

	vacancy.Version = currentVersion + 1

	err = tx.QueryRow(
		ctx,
		updateVacancyHistoryQuery,
		vacancy.ID, vacancy.Version, vacancy.Title, vacancy.Content.Description, vacancy.Salary.SalaryFrom, vacancy.Salary.SalaryTo, vacancy.Salary.Currency,
		strings.TrimSpace(vacancy.Content.Responsibilities), strings.TrimSpace(vacancy.Requirements.Description),
		vacancy.Conditions.Offer, vacancy.Requirements.ExperienceLevel, vacancy.Conditions.EmploymentType, vacancy.Conditions.WorkFormat,
		vacancy.Conditions.WorkSchedule, vacancy.Conditions.WorkHours, vacancy.Location.City, vacancy.Location.OfficeAddress,
	).Scan(
		&vacancy.ChangedAt, &vacancy.Conditions.Offer, &vacancy.Requirements.ExperienceLevel, &vacancy.Conditions.EmploymentType, &vacancy.Conditions.WorkFormat,
		&vacancy.Conditions.WorkSchedule, &vacancy.Conditions.WorkHours, &vacancy.Location.City, &vacancy.Location.OfficeAddress,
	)
	if err != nil {
		return models.Vacancy{}, err
	}

	if categoryIDs != nil {
		_, err = tx.Exec(
			ctx,
			deleteVacancyCategoriesQuery,
			vacancy.ID,
		)
		if err != nil {
			return models.Vacancy{}, err
		}

		if len(*categoryIDs) > 0 {
			_, err = tx.Exec(
				ctx,
				insertVacancyCategoriesQuery,
				vacancy.ID, *categoryIDs,
			)
			if err != nil {
				var pgErr *pgconn.PgError
				if errors.As(err, &pgErr) &&
					pgErr.Code == foreignKeyViolationCode &&
					pgErr.ConstraintName == vacancyCategoryFK {
					return models.Vacancy{}, apperrors.ErrCategoryNotFound
				}
				return models.Vacancy{}, err
			}
		}
	}

	if err := tx.QueryRow(ctx, touchVacancyQuery, vacancy.ID).Scan(&vacancy.UpdatedAt, &vacancy.ApplyUntil); err != nil {
		return models.Vacancy{}, err
	}

	if err := tx.QueryRow(ctx, selectVacancyCategoriesQuery, vacancy.ID).Scan(&vacancy.Categories); err != nil {
		return models.Vacancy{}, fmt.Errorf("get vacancy categories: %w", err)
	}

	err = tx.Commit(ctx)
	if err != nil {
		return models.Vacancy{}, err
	}
	return vacancy, nil
}

const touchVacancyQuery = `
		UPDATE
		vacancy
		SET
		updated_at = NOW()
		WHERE
		vacancy_id = $1
		RETURNING
		updated_at, to_char(apply_until, 'YYYY-MM-DD')
		`

func (r *PostgresRepository) Delete(ctx context.Context, vacancyID, employerID int64) error {
	commandTag, err := r.pool.Exec(ctx,
		deleteVacancyQuery,
		vacancyID, employerID,
	)
	if err != nil {
		return err
	}
	if commandTag.RowsAffected() == 0 {
		return apperrors.ErrNotFound
	}

	return nil
}
