package application_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/apperrors"
	dto "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/application"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/pagination"
	application "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/application/repository"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pashagolub/pgxmock/v5"
)

func TestPostgresRepository_Create_Success(t *testing.T) {
	mockPool, _ := pgxmock.NewPool()
	defer mockPool.Close()

	repo := application.NewPostgresRepository(mockPool)
	now := time.Now()

	mockPool.ExpectBegin()

	coverLetter := "Cover letter"
	rows := pgxmock.NewRows([]string{"application_id", "created_at", "updated_at"}).AddRow(1, now, now)
	mockPool.ExpectQuery(`FROM create_application`).
		WithArgs(int64(10), 1, int64(5), int64(2), &coverLetter).
		WillReturnRows(rows)

	mockPool.ExpectCommit()

	app := models.Application{
		SeekerID:       2,
		VacancyID:      10,
		VacancyVersion: 1,
		ResumeID:       5,
		CoverLetter:    &coverLetter,
	}
	res, err := repo.Create(context.Background(), app)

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

func TestCreateApplicationRollsBackOnFailure(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want error
	}{
		{"duplicate vacancy across resumes", &pgconn.PgError{Code: "23505", ConstraintName: "application_vacancy_seeker_unique"}, apperrors.ErrConflict},
		{"stale vacancy revision", &pgconn.PgError{Code: "23514"}, apperrors.ErrConflict},
		{"missing resume or vacancy", &pgconn.PgError{Code: "23503"}, apperrors.ErrNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pool, err := pgxmock.NewPool()
			if err != nil {
				t.Fatal(err)
			}
			defer pool.Close()
			pool.ExpectBegin()
			pool.ExpectQuery("FROM create_application").
				WithArgs(int64(7), 2, int64(9), int64(10), (*string)(nil)).WillReturnError(tc.err)
			pool.ExpectRollback()
			_, err = application.NewPostgresRepository(pool).Create(t.Context(), models.Application{
				VacancyID: 7, VacancyVersion: 2, ResumeID: 9, SeekerID: 10,
			})
			if !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
			if err := pool.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestVacancyApplicantsUsesOneReadSnapshot(t *testing.T) {
	for _, owned := range []bool{false, true} {
		pool, err := pgxmock.NewPool()
		if err != nil {
			t.Fatal(err)
		}
		defer pool.Close()
		now := time.Now()
		pool.ExpectBeginTx(pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
		pool.ExpectQuery(`SELECT EXISTS.*vacancy_id = \$1 AND employer_id = \$2`).
			WithArgs(int64(7), int64(20)).WillReturnRows(pgxmock.NewRows([]string{"exists"}).AddRow(owned))
		if owned {
			pool.ExpectQuery(`SELECT COUNT\(\*\).*WHERE a.vacancy_id = \$1`).
				WithArgs(int64(7)).WillReturnRows(pgxmock.NewRows([]string{"count"}).AddRow(int64(2)))
			pool.ExpectQuery(`JOIN application_resume_snapshot.*WHERE a.vacancy_id = \$1 AND \(a.created_at, a.application_id\) < \(\$2, \$3\) ORDER BY a.created_at DESC, a.application_id DESC LIMIT \$4`).
				WithArgs(int64(7), now, int64(9), 4).WillReturnRows(pgxmock.NewRows([]string{"application_id"}))
			pool.ExpectCommit()
			pool.ExpectRollback().WillReturnError(pgx.ErrTxClosed)
		} else {
			pool.ExpectRollback()
			pool.ExpectRollback().WillReturnError(pgx.ErrTxClosed)
		}
		items, total, err := application.NewPostgresRepository(pool).ListVacancyApplicants(t.Context(), 20, 7, "  ",
			pagination.Params{Limit: 4, Cursor: &pagination.Cursor{CreatedAt: now, ID: 9}})
		if owned {
			if err != nil || total != 2 || items == nil || len(items) != 0 {
				t.Fatalf("page = %v, %d, %v", items, total, err)
			}
		} else if !errors.Is(err, apperrors.ErrForbidden) {
			t.Fatalf("error = %v, want forbidden", err)
		}
		if err := pool.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestApplicantSearchFiltersCountAndPage(t *testing.T) {
	const search = `.*sp.first_name.*sp.last_name.*concat_ws.*vh.title.*snapshot.title.*snapshot.target_position`
	for _, tc := range []struct {
		name   string
		scope  string
		seek   string
		total  int64
		cursor *pagination.Cursor
		owned  bool
	}{
		{name: "employer without matches", scope: `v.employer_id`, seek: "%_"},
		{name: "vacancy after cursor", scope: `a.vacancy_id`, seek: "MoKe SeE", total: 2,
			cursor: &pagination.Cursor{CreatedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), ID: 11}, owned: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pool, err := pgxmock.NewPool()
			if err != nil {
				t.Fatal(err)
			}
			defer pool.Close()
			pool.ExpectBeginTx(pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
			id := int64(20)
			if tc.owned {
				id = 7
				pool.ExpectQuery(`SELECT EXISTS.*vacancy_id = \$1 AND employer_id = \$2`).
					WithArgs(id, int64(20)).WillReturnRows(pgxmock.NewRows([]string{"exists"}).AddRow(true))
			}
			filter := `WHERE ` + tc.scope + ` = \$1 AND \(` + search
			pool.ExpectQuery(`SELECT COUNT\(\*\).*`+filter).
				WithArgs(id, tc.seek).WillReturnRows(pgxmock.NewRows([]string{"count"}).AddRow(tc.total))
			order := `ORDER BY a.created_at DESC, a.application_id DESC`
			rows := pgxmock.NewRows([]string{"application_id"})
			if tc.cursor == nil {
				pool.ExpectQuery(`JOIN application_resume_snapshot.*`+filter+`.*`+order+` LIMIT \$3$`).
					WithArgs(id, tc.seek, 2).WillReturnRows(rows)
			} else {
				pool.ExpectQuery(`JOIN application_resume_snapshot.*`+filter+
					`.*AND \(a.created_at, a.application_id\) < \(\$3, \$4\) `+order+` LIMIT \$5$`).
					WithArgs(id, tc.seek, tc.cursor.CreatedAt, tc.cursor.ID, 2).WillReturnRows(rows)
			}
			pool.ExpectCommit()
			pool.ExpectRollback().WillReturnError(pgx.ErrTxClosed)

			repo := application.NewPostgresRepository(pool)
			params := pagination.Params{Limit: 2, Cursor: tc.cursor}
			query := " " + tc.seek + " "
			var items []models.Applicant
			var total int64
			if tc.owned {
				items, total, err = repo.ListVacancyApplicants(t.Context(), 20, id, query, params)
			} else {
				items, total, err = repo.ListEmployerApplicants(t.Context(), id, query, params)
			}
			if err != nil || items == nil || len(items) != 0 || total != tc.total {
				t.Fatalf("page = %v, total = %d, error = %v, want empty page with total %d", items, total, err, tc.total)
			}
			if err := pool.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestUpdateStatusRecordsHistoryForOwner(t *testing.T) {
	for _, rejectedByDB := range []bool{false, true} {
		pool, err := pgxmock.NewPool()
		if err != nil {
			t.Fatal(err)
		}
		defer pool.Close()

		reason := models.RejectionSkillsMismatch
		comment := "Need more Go experience"
		now := time.Now()
		query := pool.ExpectQuery(`UPDATE application AS a .* v.employer_id = \$2 .* INSERT INTO application_status_history`).
			WithArgs(int64(1), int64(20), models.ApplicationRejected, &reason, &comment)
		if rejectedByDB {
			query.WillReturnError(&pgconn.PgError{Code: "23514"})
		} else {
			query.WillReturnRows(pgxmock.NewRows([]string{"application_id", "status", "reason_code", "comment", "changed_at"}).
				AddRow(int64(1), models.ApplicationRejected, &reason, &comment, now))
		}
		got, err := application.NewPostgresRepository(pool).UpdateStatus(t.Context(), dto.UpdateStatusInput{
			ApplicationID: 1, EmployerID: 20, Status: models.ApplicationRejected, ReasonCode: &reason, Comment: &comment,
		})
		if rejectedByDB {
			if !errors.Is(err, apperrors.ErrInvalidInput) {
				t.Fatalf("error = %v, want invalid input", err)
			}
		} else if err != nil || got.ApplicationID != 1 || got.Value != models.ApplicationRejected ||
			got.ReasonCode == nil || *got.ReasonCode != reason || !got.StatusChangedAt.Equal(now) {
			t.Fatalf("status = %v, %v", got, err)
		}
		if err := pool.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	}
}
