package vacancy_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/pagination"
	dto "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/vacancy"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/vacancy/repository/vacancy"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"github.com/jackc/pgx/v5"
	"github.com/pashagolub/pgxmock/v5"
)

func TestPostgresRepository_Create_Success(t *testing.T) {
	mockPool, _ := pgxmock.NewPool()
	defer mockPool.Close()

	repo := vacancy.NewPostgresRepository(mockPool)
	now := time.Now()
	employment := models.EmploymentFull

	mockPool.ExpectBegin()

	rows := pgxmock.NewRows([]string{"vacancy_id", "created_at", "updated_at", "apply_until"}).AddRow(1, now, now, nil)
	mockPool.ExpectQuery(`INSERT INTO vacancy`).
		WithArgs(int64(10)).
		WillReturnRows(rows)

	mockPool.ExpectQuery(`INSERT INTO vacancy_history`).
		WithArgs(int64(1), "Go dev", "desc", (*float64)(nil), (*float64)(nil), models.CurrencyRUB, "Develop services", "Know Go",
			(*string)(nil), (*models.ExperienceLevel)(nil), &employment, (*models.WorkFormat)(nil),
			(*models.WorkSchedule)(nil), (*string)(nil), (*string)(nil), (*string)(nil)).
		WillReturnRows(pgxmock.NewRows([]string{
			"changed_at", "offer", "experience_level", "employment_type", "work_format",
			"work_schedule", "work_hours", "city", "office_address",
		}).AddRow(now, nil, nil, &employment, nil, nil, nil, nil, nil))

	mockPool.ExpectExec(`INSERT INTO vacancy_category`).
		WithArgs(int64(1), []int64{1, 2}).
		WillReturnResult(pgxmock.NewResult("INSERT", 2))

	mockPool.ExpectQuery(`SELECT company_name`).
		WithArgs(int64(10)).
		WillReturnRows(
			pgxmock.NewRows([]string{"company_name", "logo_key"}).
				AddRow("Test Company", "logos/10/test"),
		)

	wantCategories := []string{"Backend", "Go"}
	expectVacancyCategories(mockPool, wantCategories)
	mockPool.ExpectCommit()

	v := models.Vacancy{
		Title:      "Go dev",
		Conditions: models.VacancyConditions{EmploymentType: &employment},
		Company: models.VacancyCompany{
			EmployerID: 10,
		},
		Content: models.VacancyContent{
			Description:      "desc",
			Responsibilities: "Develop services",
		},
		Requirements: models.VacancyRequirements{
			Description: "Know Go",
		},
		Salary: models.VacancySalary{
			Currency: models.CurrencyRUB,
		},
	}

	res, err := repo.Create(context.Background(), v, []int64{1, 2})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !slices.Equal(res.Categories, wantCategories) {
		t.Errorf("categories = %v, want %v", res.Categories, wantCategories)
	}
	if res.ID != 1 {
		t.Errorf("expected ID 1, got %d", res.ID)
	}

	if res.Company.Name != "Test Company" {
		t.Errorf("expected Test Company, got %s", res.Company.Name)
	}

	if res.Company.LogoURL == nil || *res.Company.LogoURL != "/api/employers/10/logo" {
		t.Errorf("unexpected logo URL: %v", res.Company.LogoURL)
	}

	if err := mockPool.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled expectations: %v", err)
	}
}

func TestPostgresRepository_GetByID_Success(t *testing.T) {
	mockPool, _ := pgxmock.NewPool()
	defer mockPool.Close()

	repo := vacancy.NewPostgresRepository(mockPool)
	now := time.Now()

	rows := pgxmock.NewRows([]string{
		"vacancy_id", "version", "employer_id", "company_name",
		"title", "description", "salary_from", "salary_to",
		"currency", "created_at", "logo_key", "responsibilities", "requirements",
		"updated_at", "changed_at", "apply_until", "offer", "experience_level", "employment_type",
		"work_format", "work_schedule", "work_hours", "city", "office_address", "categories", "is_favorite",
	}).AddRow(
		1, 1, 10, "Test Company",
		"Go dev", "desc", nil, nil, models.CurrencyRUB, now, "", "", "",
		now, now, nil, nil, nil, nil, nil, nil, nil, nil, nil, []string{"Backend"}, true,
	)

	viewerID := int64(2)
	mockPool.ExpectQuery(`EXISTS .*FROM favorite_vacancy f WHERE f.vacancy_id = v.vacancy_id AND f.user_id = \$2`).
		WithArgs(int64(1), &viewerID).
		WillReturnRows(rows)

	res, err := repo.GetByID(context.Background(), 1, &viewerID)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !slices.Equal(res.Categories, []string{"Backend"}) {
		t.Errorf("unexpected categories: %v", res.Categories)
	}
	if res.Title != "Go dev" || !res.IsFavorite {
		t.Errorf("unexpected vacancy: %+v", res)
	}
	if res.Company.LogoURL != nil {
		t.Errorf("expected nil logo URL, got %v", res.Company.LogoURL)
	}
}

func expectVacancyCategories(mockPool pgxmock.PgxPoolIface, names []string) {
	mockPool.ExpectQuery(`SELECT ARRAY\(.*FROM vacancy_category`).
		WithArgs(int64(1)).
		WillReturnRows(pgxmock.NewRows([]string{"categories"}).AddRow(names))
}

func TestPostgresRepository_Update_ReturnsCategoryNames(t *testing.T) {
	for _, tc := range []struct {
		name string
		ids  *[]int64
		want []string
	}{
		{name: "unchanged", want: []string{"Backend"}},
		{name: "replaced", ids: &[]int64{2}, want: []string{"Go"}},
		{name: "cleared", ids: &[]int64{}, want: []string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mockPool, err := pgxmock.NewPool()
			if err != nil {
				t.Fatal(err)
			}
			defer mockPool.Close()

			repo := vacancy.NewPostgresRepository(mockPool)
			now := time.Now()
			mockPool.ExpectBegin()
			mockPool.ExpectQuery("SELECT employer_id").WithArgs(int64(1)).
				WillReturnRows(pgxmock.NewRows([]string{"employer_id"}).AddRow(int64(10)))
			mockPool.ExpectQuery(`SELECT COALESCE\(MAX\(version\)`).
				WithArgs(int64(1)).
				WillReturnRows(pgxmock.NewRows([]string{"version"}).AddRow(1))
			mockPool.ExpectQuery("WITH new_version AS").
				WithArgs(int64(1), 2, "Go dev", "desc", (*float64)(nil), (*float64)(nil), models.CurrencyRUB, "Develop services", "Know Go",
					(*string)(nil), (*models.ExperienceLevel)(nil), (*models.EmploymentType)(nil), (*models.WorkFormat)(nil),
					(*models.WorkSchedule)(nil), (*string)(nil), (*string)(nil), (*string)(nil)).
				WillReturnRows(pgxmock.NewRows([]string{
					"changed_at", "offer", "experience_level", "employment_type", "work_format",
					"work_schedule", "work_hours", "city", "office_address",
				}).AddRow(now, nil, nil, nil, nil, nil, nil, nil, nil))
			if tc.ids != nil {
				mockPool.ExpectExec("DELETE FROM vacancy_category").WithArgs(int64(1)).
					WillReturnResult(pgxmock.NewResult("DELETE", 1))
				if len(*tc.ids) > 0 {
					mockPool.ExpectExec("INSERT INTO vacancy_category").WithArgs(int64(1), *tc.ids).
						WillReturnResult(pgxmock.NewResult("INSERT", 1))
				}
			}
			mockPool.ExpectQuery("UPDATE vacancy SET updated_at").WithArgs(int64(1)).
				WillReturnRows(pgxmock.NewRows([]string{"updated_at", "apply_until"}).AddRow(now, nil))
			expectVacancyCategories(mockPool, tc.want)
			mockPool.ExpectCommit()

			got, err := repo.Update(t.Context(), models.Vacancy{
				ID:           1,
				Version:      1,
				Title:        "Go dev",
				Company:      models.VacancyCompany{EmployerID: 10},
				Content:      models.VacancyContent{Description: "desc", Responsibilities: "Develop services"},
				Requirements: models.VacancyRequirements{Description: "Know Go"},
				Salary:       models.VacancySalary{Currency: models.CurrencyRUB},
				Categories:   []string{"Stale"},
			}, tc.ids)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got.Categories, tc.want) || got.Categories == nil {
				t.Errorf("categories = %#v, want %#v", got.Categories, tc.want)
			}
			if err := mockPool.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestPostgresRepository_ListByEmployer_EmptyPage(t *testing.T) {
	mockPool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer mockPool.Close()

	cursor := &pagination.Cursor{CreatedAt: time.Now(), ID: 10}
	mockPool.ExpectBeginTx(pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	mockPool.ExpectQuery(`SELECT COUNT\(\*\).*AND v.employer_id = \$1`).
		WithArgs(int64(10), "", []string(nil), []string(nil)).
		WillReturnRows(pgxmock.NewRows([]string{"count"}).AddRow(int64(6)))
	mockPool.ExpectQuery(`AND v.employer_id = \$1.*\(v.created_at, v.vacancy_id\) > \(\$5, \$6\).*ORDER BY v.created_at ASC, v.vacancy_id ASC LIMIT \$7`).
		WithArgs(int64(10), "", []string(nil), []string(nil), cursor.CreatedAt, cursor.ID, 5).
		WillReturnRows(pgxmock.NewRows(nil))
	mockPool.ExpectCommit()
	mockPool.ExpectRollback().WillReturnError(pgx.ErrTxClosed)

	items, total, err := vacancy.NewPostgresRepository(mockPool).ListByEmployer(context.Background(), 10, pagination.Params{Cursor: cursor, Limit: 5}, dto.EmployerFilters{})
	if err != nil || total != 6 || items == nil || len(items) != 0 {
		t.Fatalf("items = %v, total = %d, err = %v", items, total, err)
	}
	if err := mockPool.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
func TestCatalogFiltersApplyToCountAndPage(t *testing.T) {
	pool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	from, to := 100000.0, 150000.0
	filters := dto.CatalogFilters{
		CategoryIDs: []int64{1, 2}, CategoryNames: []string{"Engineering"}, EmployerID: 7, WorkFormats: []string{"remote", "hybrid"},
		EmploymentTypes: []string{"full"}, WorkSchedules: []string{"5_2"},
		Experience: []string{"1_3"}, Cities: []string{"Moscow"}, SalaryFrom: &from, SalaryTo: &to,
	}
	predicates := `strpos\(lower\(vh.title\).*lower\(ep.company_name\).*vc.category_id = ANY\(\$2::bigint\[\]\).*unnest\(\$3::text\[\]\).*v.employer_id = \$4.*vh.work_format = ANY\(\$5::text\[\]\).*vh.employment_type.*vh.work_schedule.*vh.experience_level.*unnest\(\$9::text\[\]\).*vh.currency = \$10.*COALESCE\(vh.salary_to, vh.salary_from\) >= \$11.*COALESCE\(vh.salary_from, vh.salary_to\) <= \$12`
	args := []any{"go", filters.CategoryIDs, filters.CategoryNames, filters.EmployerID, filters.WorkFormats, filters.EmploymentTypes, filters.WorkSchedules, filters.Experience, filters.Cities, "RUB", &from, &to}
	pool.ExpectBeginTx(pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	pool.ExpectQuery(`SELECT COUNT\(\*\).*` + predicates).
		WithArgs(args...).WillReturnRows(pgxmock.NewRows([]string{"count"}).AddRow(int64(0)))
	viewerID := int64(2)
	pool.ExpectQuery(`EXISTS .*f.user_id = \$16.*` + predicates + `.* ORDER BY v.created_at ASC, v.vacancy_id ASC LIMIT \$15$`).
		WithArgs(append(args, nil, nil, 5, &viewerID)...).WillReturnRows(pgxmock.NewRows(nil))
	pool.ExpectCommit()
	pool.ExpectRollback().WillReturnError(pgx.ErrTxClosed)

	items, total, err := vacancy.NewPostgresRepository(pool).ListVacancies(t.Context(), pagination.Params{Limit: 5}, " go ", filters, &viewerID)
	if err != nil || total != 0 || items == nil || len(items) != 0 {
		t.Fatalf("items = %v, total = %d, err = %v", items, total, err)
	}
	if err := pool.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestEmployerVacancyFiltersUseLatestStatusAndDescendingCursor(t *testing.T) {
	pool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	filters := dto.EmployerFilters{Query: "Go", Applications: []string{"new", "none"}, Deadline: []string{"soon", "none"}}
	stamp := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	params := pagination.Params{Sort: pagination.SortNewest, Limit: 3, Cursor: &pagination.Cursor{CreatedAt: stamp, ID: 9}}
	filterSQL := `v.employer_id = \$1.*lower\(vh.title\).*NOT EXISTS.*ORDER BY h.changed_at DESC, h.status_history_id DESC LIMIT 1.*latest.status.*v.apply_until IS NULL.*BETWEEN CURRENT_DATE AND CURRENT_DATE \+ 7`
	pool.ExpectBeginTx(pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	pool.ExpectQuery(`SELECT COUNT\(\*\).*`+filterSQL).
		WithArgs(int64(10), "Go", filters.Applications, filters.Deadline).
		WillReturnRows(pgxmock.NewRows([]string{"count"}).AddRow(int64(4)))
	pool.ExpectQuery(filterSQL+`.*\(v.created_at, v.vacancy_id\) < \(\$5, \$6\).*ORDER BY v.created_at DESC, v.vacancy_id DESC LIMIT \$7$`).
		WithArgs(int64(10), "Go", filters.Applications, filters.Deadline, stamp, int64(9), 3).WillReturnRows(pgxmock.NewRows(nil))
	pool.ExpectCommit()
	pool.ExpectRollback().WillReturnError(pgx.ErrTxClosed)

	items, total, err := vacancy.NewPostgresRepository(pool).ListByEmployer(t.Context(), 10, params, filters)
	if err != nil || total != 4 || len(items) != 0 {
		t.Fatalf("items = %v, total = %d, err = %v", items, total, err)
	}
	if err := pool.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
