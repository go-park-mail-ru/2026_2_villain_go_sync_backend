package resume_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/apperrors"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/pagination"
	dto "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/resume"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/seeker/repository/resume"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"github.com/jackc/pgx/v5"
	"github.com/pashagolub/pgxmock/v5"
)

func TestPostgresRepository_Create_Success(t *testing.T) {
	mockPool, _ := pgxmock.NewPool()
	defer mockPool.Close()

	repo := resume.NewPostgresRepository(mockPool)
	now := time.Now()
	targetPosition := "Engineer"

	rows := pgxmock.NewRows([]string{"resume_id", "created_at", "updated_at", "target_position", "city", "employment_type", "work_format", "work_schedule", "salary_from", "portfolio_url", "languages"}).
		AddRow(1, now, now, &targetPosition, nil, nil, nil, nil, nil, nil, nil)

	mockPool.ExpectBegin()
	mockPool.ExpectQuery(`INSERT INTO resume`).
		WithArgs(10, "Go dev", "desc", "exp", "edu", &targetPosition, (*string)(nil), (*models.EmploymentType)(nil), (*models.WorkFormat)(nil), (*models.WorkSchedule)(nil), (*float64)(nil), (*string)(nil), (*string)(nil)).
		WillReturnRows(rows)
	expectCareerDetails(mockPool, "resume")
	mockPool.ExpectCommit()
	mockPool.ExpectRollback().WillReturnError(pgx.ErrTxClosed)

	res, err := repo.Create(context.Background(), models.Resume{
		SeekerID:    10,
		Title:       "Go dev",
		Preferences: models.ResumePreferences{TargetPosition: &targetPosition},
		Content: models.ResumeContent{
			Description: "desc",
			Experience:  "exp",
			Education:   "edu",
		},
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.ID != 1 {
		t.Errorf("expected ID 1, got %d", res.ID)
	}
	if err := mockPool.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled expectations: %v", err)
	}
}

func TestPostgresRepository_GetByID_Success(t *testing.T) {
	mockPool, _ := pgxmock.NewPool()
	defer mockPool.Close()

	repo := resume.NewPostgresRepository(mockPool)
	now := time.Now()

	rows := pgxmock.NewRows([]string{"resume_id", "seeker_id", "title", "description", "experience", "education", "created_at", "updated_at", "target_position", "city", "employment_type", "work_format", "work_schedule", "salary_from", "portfolio_url", "languages", "has_application"}).
		AddRow(1, 10, "Go dev", "desc", "exp", "edu", now, now, nil, nil, nil, nil, nil, nil, nil, nil, false)

	mockPool.ExpectBeginTx(pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	mockPool.ExpectQuery(`SELECT resume_id`).
		WithArgs(1, 10, false).
		WillReturnRows(rows)
	expectCareerDetails(mockPool, "resume")
	mockPool.ExpectCommit()
	mockPool.ExpectRollback().WillReturnError(pgx.ErrTxClosed)

	res, err := repo.GetByID(context.Background(), 1, models.ResumeViewer{UserID: 10, Role: models.RoleSeeker})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Title != "Go dev" {
		t.Errorf("expected Go dev, got %s", res.Title)
	}
}

func TestPostgresRepository_GetByID_NotFound(t *testing.T) {
	mockPool, _ := pgxmock.NewPool()
	defer mockPool.Close()

	repo := resume.NewPostgresRepository(mockPool)

	mockPool.ExpectBeginTx(pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	mockPool.ExpectQuery(`SELECT resume_id`).
		WithArgs(1, 10, false).
		WillReturnError(pgx.ErrNoRows)
	mockPool.ExpectRollback()
	mockPool.ExpectRollback().WillReturnError(pgx.ErrTxClosed)

	_, err := repo.GetByID(context.Background(), 1, models.ResumeViewer{UserID: 10, Role: models.RoleSeeker})

	if !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

func TestPostgresRepository_GetForPDF(t *testing.T) {
	for _, tc := range []struct {
		name, email, salary string
	}{
		{"fractional salary", "contact@example.com", "100000.50"},
		{"maximum salary", "", "9999999999.99"},
		{"zero salary", "", "0.00"},
		{"null salary and contacts", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pool, err := pgxmock.NewPool()
			if err != nil {
				t.Fatal(err)
			}
			defer pool.Close()

			var salary *string
			if tc.salary != "" {
				salary = &tc.salary
			}
			rows := pgxmock.NewRows([]string{
				"seeker_id", "first_name", "last_name", "phone", "contact_email", "messenger", "about",
				"title", "description", "experience_text", "education_text", "target_position", "city",
				"employment_type", "work_format", "work_schedule", "languages", "portfolio_url", "salary_from", "has_application",
			}).AddRow(10, "Иван", "Иванов", "", tc.email, "", "", "CV", "", "", "", "Go", "", "", "", "", "", "", salary, false)

			pool.ExpectBeginTx(pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
			pool.ExpectQuery(`COALESCE\(sp.contact_email, ''\).*r.salary_from::text, CASE WHEN .*snapshot.source_resume_id = r.resume_id.* FROM resume r LEFT JOIN seeker_profile sp ON sp.user_id = r.seeker_id LEFT JOIN resume_legacy_content.*r.deleted_at IS NULL`).
				WithArgs(7, 10, false).WillReturnRows(rows)
			pool.ExpectQuery("FROM resume_experience").WithArgs([]int64{7}).WillReturnRows(pgxmock.NewRows([]string{
				"resume_id", "company_name", "position_title", "started_on", "ended_on", "is_current", "achievements",
			}).AddRow(int64(7), new("Company"), nil, nil, nil, true, nil))
			pool.ExpectQuery("FROM resume_education").WithArgs([]int64{7}).WillReturnRows(pgxmock.NewRows([]string{
				"resume_id", "record_type", "institution", "completion_year", "specialization",
			}).AddRow(int64(7), nil, new("University"), nil, nil))
			pool.ExpectQuery("FROM resume_skill").WithArgs([]int64{7}).WillReturnRows(pgxmock.NewRows([]string{"resume_id", "name"}).AddRow(int64(7), "Go"))
			pool.ExpectQuery("FROM resume_project").WithArgs([]int64{7}).WillReturnRows(pgxmock.NewRows([]string{
				"resume_id", "title", "url", "description",
			}).AddRow(int64(7), new("Project"), nil, nil))
			pool.ExpectCommit()
			pool.ExpectRollback().WillReturnError(pgx.ErrTxClosed)

			got, err := resume.NewPostgresRepository(pool).GetForPDF(t.Context(), 7, models.ResumeViewer{UserID: 10, Role: models.RoleSeeker})
			if err != nil {
				t.Fatal(err)
			}
			want := dto.ResumeData{
				FirstName: "Иван", LastName: "Иванов", Email: tc.email,
				Title: "CV", TargetPosition: "Go", SalaryFrom: salary,
				CareerDetails: models.CareerDetails{
					ExperienceItems: []models.ExperienceItem{{CompanyName: new("Company"), IsCurrent: true}},
					EducationItems:  []models.EducationItem{{Institution: new("University")}},
					Skills:          []models.NamedItem{{Name: "Go"}},
					Projects:        []models.ProjectItem{{Title: new("Project")}},
				},
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("GetForPDF() = %+v, want %+v", got, want)
			}
			if err := pool.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestPostgresRepository_ListBySeekerID_Success(t *testing.T) {
	mockPool, _ := pgxmock.NewPool()
	defer mockPool.Close()

	repo := resume.NewPostgresRepository(mockPool)
	now := time.Now()

	rows := pgxmock.NewRows([]string{"resume_id", "seeker_id", "title", "description", "experience", "education", "created_at", "updated_at", "target_position", "city", "employment_type", "work_format", "work_schedule", "salary_from", "portfolio_url", "languages"}).
		AddRow(1, 10, "Go dev", "desc", "exp", "edu", now, now, nil, nil, nil, nil, nil, nil, nil, nil).
		AddRow(2, 10, "C++ dev", "desc", "exp", "edu", now, now, nil, nil, nil, nil, nil, nil, nil, nil)

	mockPool.ExpectBeginTx(pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	mockPool.ExpectQuery(`WHERE r.seeker_id = \$3.*lower\(r.title\).*lower\(r.target_position\).*r.updated_at >= NOW\(\).*ORDER BY r.created_at ASC, r.resume_id ASC`).
		WithArgs("dev", 7, 10).
		WillReturnRows(rows)
	expectCareerDetails(mockPool, "resume")
	mockPool.ExpectCommit()
	mockPool.ExpectRollback().WillReturnError(pgx.ErrTxClosed)

	resumes, err := repo.ListBySeekerID(context.Background(), 10, dto.ListFilters{Query: "dev", Days: 7, Sort: pagination.SortOldest})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resumes) != 2 {
		t.Errorf("expected 2 resumes, got %d", len(resumes))
	}
}

func TestPostgresRepository_Update_Success(t *testing.T) {
	mockPool, _ := pgxmock.NewPool()
	defer mockPool.Close()

	repo := resume.NewPostgresRepository(mockPool)
	now := time.Now()
	targetPosition := "Engineer"

	rows := pgxmock.NewRows([]string{
		"seeker_id", "created_at", "updated_at",
		"target_position", "city", "employment_type", "work_format", "work_schedule", "salary_from", "portfolio_url", "languages",
	}).AddRow(10, now, now, &targetPosition, nil, nil, nil, nil, nil, nil, nil)

	mockPool.ExpectBegin()
	mockPool.ExpectQuery(`UPDATE resume`).
		WithArgs("Updated Title", "desc", "exp", "edu", 1, 10, &targetPosition, (*string)(nil), (*models.EmploymentType)(nil), (*models.WorkFormat)(nil), (*models.WorkSchedule)(nil), (*float64)(nil), (*string)(nil), (*string)(nil), true).
		WillReturnRows(rows)
	expectCareerDetails(mockPool, "resume")
	mockPool.ExpectCommit()
	mockPool.ExpectRollback().WillReturnError(pgx.ErrTxClosed)

	res, err := repo.Update(context.Background(), dto.UpdateInput{Resume: models.Resume{
		ID:          1,
		Title:       "Updated Title",
		Preferences: models.ResumePreferences{TargetPosition: &targetPosition},
		Content: models.ResumeContent{
			Description: "desc",
			Experience:  "exp",
			Education:   "edu",
		},
	}, ClearSalaryFrom: true}, 10)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.UpdatedAt.IsZero() {
		t.Error("expected UpdatedAt to be set")
	}
	if res.CreatedAt.IsZero() {
		t.Error("expected CreatedAt to be set")
	}
}

func TestPostgresRepository_Delete_Success(t *testing.T) {
	mockPool, _ := pgxmock.NewPool()
	defer mockPool.Close()

	repo := resume.NewPostgresRepository(mockPool)

	mockPool.ExpectExec(`DELETE FROM resume`).
		WithArgs(1, 10).
		WillReturnResult(pgxmock.NewResult("DELETE", 1))

	err := repo.Delete(context.Background(), 1, 10)

	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestPostgresRepository_Delete_NoContent(t *testing.T) {
	mockPool, _ := pgxmock.NewPool()
	defer mockPool.Close()

	repo := resume.NewPostgresRepository(mockPool)

	mockPool.ExpectExec(`DELETE FROM resume`).
		WithArgs(1, 10).
		WillReturnResult(pgxmock.NewResult("DELETE", 0))

	err := repo.Delete(context.Background(), 1, 10)

	if !errors.Is(err, apperrors.ErrNoContent) {
		t.Errorf("expected ErrNoContent, got %v", err)
	}
}

func expectCareerDetails(pool pgxmock.PgxPoolIface, prefix string) {
	for _, section := range []string{"experience", "education", "skill", "project"} {
		pool.ExpectQuery("FROM " + prefix + "_" + section).
			WithArgs(pgxmock.AnyArg()).
			WillReturnRows(pgxmock.NewRows(nil))
	}
}

func TestResumeReadAccessBeforeCareer(t *testing.T) {
	for _, tc := range []struct {
		name    string
		viewer  models.ResumeViewer
		applied bool
		wantErr error
	}{
		{"owner", models.ResumeViewer{UserID: 10, Role: models.RoleSeeker}, false, nil},
		{"other", models.ResumeViewer{UserID: 11, Role: models.RoleSeeker}, false, apperrors.ErrForbidden},
		{"employer with application", models.ResumeViewer{UserID: 42, Role: models.RoleEmployer}, true, nil},
		{"employer without application", models.ResumeViewer{UserID: 42, Role: models.RoleEmployer}, false, apperrors.ErrForbidden},
		{"unknown role", models.ResumeViewer{UserID: 10}, false, apperrors.ErrForbidden},
	} {
		for _, method := range []string{"GetByID", "GetForPDF"} {
			t.Run(method+"/"+tc.name, func(t *testing.T) {
				pool, err := pgxmock.NewPool()
				if err != nil {
					t.Fatal(err)
				}
				defer pool.Close()
				repo := resume.NewPostgresRepository(pool)
				pool.ExpectBeginTx(pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
				values := []any{7, 10, "CV", "", "", "", time.Now(), time.Now(), nil, nil, nil, nil, nil, nil, nil, nil, tc.applied}
				if method == "GetForPDF" {
					values = []any{10, "", "", "", "", "", "", "CV", "", "", "", "Go", "", "", "", "", "", "", nil, tc.applied}
				}
				pool.ExpectQuery(`CASE WHEN .*EXISTS .*snapshot.source_resume_id = r.resume_id AND v.employer_id = \$2`).
					WithArgs(7, tc.viewer.UserID, tc.viewer.Role.IsEmployer()).
					WillReturnRows(pgxmock.NewRows(make([]string, len(values))).AddRow(values...))
				if tc.wantErr == nil {
					expectCareerDetails(pool, "resume")
					pool.ExpectCommit()
				} else {
					pool.ExpectRollback()
				}
				pool.ExpectRollback().WillReturnError(pgx.ErrTxClosed)
				if method == "GetForPDF" {
					_, err = repo.GetForPDF(t.Context(), 7, tc.viewer)
				} else {
					_, err = repo.GetByID(t.Context(), 7, tc.viewer)
				}
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("got %v, want %v", err, tc.wantErr)
				}
				if err := pool.ExpectationsWereMet(); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

func TestPostgresRepository_ListApplicantResumes(t *testing.T) {
	pool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	pool.ExpectBeginTx(pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	pool.ExpectQuery(`WHERE r.seeker_id = \$3 AND r.deleted_at IS NULL AND EXISTS \( SELECT 1 FROM application a JOIN vacancy v ON a.vacancy_id = v.vacancy_id JOIN application_resume_snapshot snapshot ON snapshot.application_id = a.application_id WHERE snapshot.source_resume_id = r.resume_id AND v.employer_id = \$4 \).*ORDER BY r.created_at DESC`).
		WithArgs("", 0, 10, 20).WillReturnRows(pgxmock.NewRows([]string{"resume_id"}))
	pool.ExpectCommit()
	pool.ExpectRollback().WillReturnError(pgx.ErrTxClosed)
	items, err := resume.NewPostgresRepository(pool).ListApplicantResumes(t.Context(), 10, 20, dto.ListFilters{})
	if err != nil || items == nil || len(items) != 0 {
		t.Fatalf("list = %v, %v, want empty list", items, err)
	}
	if err := pool.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
