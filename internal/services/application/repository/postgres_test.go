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
				WithArgs(int64(7), "", (*int64)(nil), (*time.Time)(nil), (*time.Time)(nil)).WillReturnRows(pgxmock.NewRows([]string{"count"}).AddRow(int64(2)))
			pool.ExpectQuery(`JOIN application_resume_snapshot.*WHERE a.vacancy_id = \$1.*\(a.created_at, a.application_id\) < \(\$6, \$7::bigint\)\) ORDER BY a.created_at DESC, a.application_id DESC LIMIT \$8`).
				WithArgs(int64(7), "", (*int64)(nil), (*time.Time)(nil), (*time.Time)(nil), now, int64(9), 4).WillReturnRows(pgxmock.NewRows([]string{"application_id"}))
			pool.ExpectCommit()
			pool.ExpectRollback().WillReturnError(pgx.ErrTxClosed)
		} else {
			pool.ExpectRollback()
			pool.ExpectRollback().WillReturnError(pgx.ErrTxClosed)
		}
		items, total, err := application.NewPostgresRepository(pool).ListVacancyApplicants(t.Context(), 20, 7, "  ",
			pagination.Params{Limit: 4, Cursor: &pagination.Cursor{CreatedAt: now, ID: 9}}, dto.ApplicantFilters{})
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
			filter := `WHERE ` + tc.scope + ` = \$1 AND \(\$2::text = .*\(` + search
			pool.ExpectQuery(`SELECT COUNT\(\*\).*`+filter).
				WithArgs(id, tc.seek, (*int64)(nil), (*time.Time)(nil), (*time.Time)(nil)).WillReturnRows(pgxmock.NewRows([]string{"count"}).AddRow(tc.total))
			order := `ORDER BY a.created_at DESC, a.application_id DESC`
			rows := pgxmock.NewRows([]string{"application_id"})
			if tc.cursor == nil {
				pool.ExpectQuery(`JOIN application_resume_snapshot.*`+filter+`.*`+order+` LIMIT \$8$`).
					WithArgs(id, tc.seek, (*int64)(nil), (*time.Time)(nil), (*time.Time)(nil), nil, nil, 2).WillReturnRows(rows)
			} else {
				pool.ExpectQuery(`JOIN application_resume_snapshot.*`+filter+
					`.*\(a.created_at, a.application_id\) < \(\$6, \$7::bigint\)\) `+order+` LIMIT \$8$`).
					WithArgs(id, tc.seek, (*int64)(nil), (*time.Time)(nil), (*time.Time)(nil), tc.cursor.CreatedAt, tc.cursor.ID, 2).WillReturnRows(rows)
			}
			pool.ExpectCommit()
			pool.ExpectRollback().WillReturnError(pgx.ErrTxClosed)

			repo := application.NewPostgresRepository(pool)
			params := pagination.Params{Limit: 2, Cursor: tc.cursor}
			query := " " + tc.seek + " "
			var items []models.Applicant
			var total int64
			if tc.owned {
				items, total, err = repo.ListVacancyApplicants(t.Context(), 20, id, query, params, dto.ApplicantFilters{})
			} else {
				items, total, err = repo.ListEmployerApplicants(t.Context(), id, query, params, dto.ApplicantFilters{})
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
func TestSeekerApplicationsFilteredHistoryPage(t *testing.T) {
	pool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	stamp := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	changedAt := stamp.Add(time.Hour)
	statuses := []models.ApplicationStatusValue{models.ApplicationOffer, models.ApplicationRejected}
	reason := models.RejectionSkillsMismatch
	explanation := "Для роли нужен опыт разработки на Go"
	columns := []string{
		"id", "seeker", "vacancy_id", "version", "cover_letter", "created_at", "updated_at",
		"resume_id", "vacancy_title", "company_name", "resume_title", "status", "reason", "comment", "changed_at",
	}
	rows := pgxmock.NewRows(columns).
		AddRow(int64(21), int64(7), int64(10), 1, nil, stamp, changedAt, nil, "Go", "Studio", "CV", models.ApplicationRejected, &reason, &explanation, changedAt).
		AddRow(int64(22), int64(7), int64(11), 1, nil, stamp, changedAt, nil, "Go", "Studio", "CV", models.ApplicationOffer, nil, nil, changedAt)
	history := pgxmock.NewRows([]string{"application_id", "status", "reason_code", "comment", "changed_at"}).
		AddRow(int64(21), models.ApplicationCreated, nil, nil, stamp).
		AddRow(int64(21), models.ApplicationRejected, &reason, &explanation, changedAt).
		AddRow(int64(22), models.ApplicationOffer, nil, nil, changedAt)
	filter := `WHERE a.seeker_id = \$1.*lower\(vh.title\).*lower\(ep.company_name\).*COALESCE\(latest.status, 'created'\) = ANY\(\$3\)`
	pool.ExpectBeginTx(pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	pool.ExpectQuery(`SELECT COUNT\(\*\).*`+filter).
		WithArgs(int64(7), "studio", statuses).WillReturnRows(pgxmock.NewRows([]string{"count"}).AddRow(int64(9)))
	pool.ExpectQuery(`latest.reason_code, latest.comment.*`+filter+
		`.*\(a.created_at, a.application_id\) > \(\$4, \$5::bigint\)\) ORDER BY a.created_at ASC, a.application_id ASC LIMIT \$6$`).
		WithArgs(int64(7), "studio", statuses, stamp, int64(20), 3).WillReturnRows(rows)
	pool.ExpectQuery(`SELECT application_id, status, reason_code, comment, changed_at FROM application_status_history WHERE application_id = ANY\(\$1::bigint\[\]\) ORDER BY application_id, changed_at, status_history_id`).
		WithArgs([]int64{21, 22}).WillReturnRows(history)
	pool.ExpectCommit()
	pool.ExpectRollback().WillReturnError(pgx.ErrTxClosed)

	params := pagination.Params{Sort: pagination.SortOldest, Limit: 3, Cursor: &pagination.Cursor{CreatedAt: stamp, ID: 20}}
	items, total, err := application.NewPostgresRepository(pool).ListBySeeker(t.Context(), 7, params, dto.SeekerFilters{Query: " studio ", Statuses: statuses})
	if err != nil || len(items) != 2 || total != 9 {
		t.Fatalf("items = %v, total = %d, err = %v", items, total, err)
	}
	for _, item := range items {
		h := item.StatusHistory
		if len(h) != 2 || h[0].Value != models.ApplicationCreated || !h[0].StatusChangedAt.Equal(stamp) ||
			h[0].StatusComment != nil || h[1].Value != item.Status.Value {
			t.Fatalf("invalid history for %d: %v", item.ID, h)
		}
	}
	for _, comment := range []*string{items[0].Status.StatusComment, items[0].StatusHistory[1].StatusComment} {
		if comment == nil || *comment != explanation {
			t.Fatalf("rejection explanation missing: %v", comment)
		}
	}
	if items[1].Status.StatusComment != nil || items[1].StatusHistory[1].StatusComment != nil {
		t.Fatal("unexpected explanation on offer")
	}
	if got := items[0].StatusHistory[1].ReasonCode; got == nil || *got != reason {
		t.Fatalf("unexpected rejection reason %v", got)
	}
	if err := pool.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
func TestEmployerApplicantsPeriodAndHistory(t *testing.T) {
	pool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var vacancyID int64 = 7
	filters, err := dto.NewApplicantFilters(&vacancyID, "2026-11-01", "2026-11-15")
	if err != nil {
		t.Fatal(err)
	}
	stamp := filters.AppliedFrom.Add(time.Hour)
	changed := stamp.Add(time.Hour)
	reason := models.RejectionSkillsMismatch
	comment := "Rejection explanation"
	historyID, employerID := int64(9), int64(20)
	rows := pgxmock.NewRows([]string{
		"first_name", "last_name", "status", "created_at", "resume_title", "id", "vacancy_id", "vacancy_title",
		"seeker_id", "resume_id", "cover_letter", "avatar_key", "updated_at", "vacancy_version",
		"history_id", "comment", "changed_at", "changed_by", "reason_code",
		"captured_at", "description", "experience", "education", "portfolio_url", "languages",
		"target_position", "city", "employment_type", "work_format", "work_schedule", "salary_from",
	}).AddRow("Anna", "Example", models.ApplicationRejected, stamp, "CV", int64(11), vacancyID, "Go",
		int64(10), nil, nil, "", changed, 1, &historyID, &comment, &changed, &employerID, &reason,
		stamp, "Submitted description", "Prior work", "", nil, nil, nil, nil, nil, nil, nil, nil)
	filter := `WHERE v.employer_id = \$1.*snapshot.target_position.*a.vacancy_id = \$3\).*a.created_at >= \$4\).*a.created_at < \$5\)`
	appliedBefore := filters.AppliedTo.AddDate(0, 0, 1)
	args := []any{int64(20), "anna", filters.VacancyID, filters.AppliedFrom, &appliedBefore}
	pool.ExpectBeginTx(pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	pool.ExpectQuery(`SELECT COUNT\(\*\).*` + filter).
		WithArgs(args...).WillReturnRows(pgxmock.NewRows([]string{"count"}).AddRow(int64(1)))
	pool.ExpectQuery(filter + `.*ORDER BY a.created_at DESC, a.application_id DESC LIMIT \$8$`).
		WithArgs(append(args, nil, nil, 2)...).WillReturnRows(rows)
	pool.ExpectQuery(`SELECT application_id, status, reason_code, comment, changed_at FROM application_status_history WHERE application_id = ANY\(\$1::bigint\[\]\) ORDER BY application_id, changed_at, status_history_id`).
		WithArgs([]int64{11}).
		WillReturnRows(pgxmock.NewRows([]string{"application_id", "status", "reason_code", "comment", "changed_at"}).
			AddRow(int64(11), models.ApplicationCreated, nil, nil, stamp).
			AddRow(int64(11), models.ApplicationRejected, &reason, &comment, changed))
	expectApplicantSnapshotCareer(pool, 11, "Go")
	pool.ExpectCommit()
	pool.ExpectRollback().WillReturnError(pgx.ErrTxClosed)

	items, total, err := application.NewPostgresRepository(pool).ListEmployerApplicants(t.Context(), 20, "anna", pagination.Params{Limit: 2}, filters)
	if err != nil || len(items) != 1 || total != 1 {
		t.Fatalf("items = %v, total = %d, err = %v", items, total, err)
	}
	snapshot := items[0].Resume.Snapshot
	if snapshot == nil || !snapshot.CapturedAt.Equal(stamp) || snapshot.Content.Description != "Submitted description" ||
		snapshot.Content.Experience != "Prior work" || len(snapshot.Career.Skills) != 1 || snapshot.Career.Skills[0].Name != "Go" {
		t.Fatalf("unexpected snapshot: %+v", snapshot)
	}
	history := items[0].StatusHistory
	if len(history) != 2 || history[0].Value != models.ApplicationCreated || history[1].Value != models.ApplicationRejected ||
		history[1].StatusComment == nil || *history[1].StatusComment != comment {
		t.Fatalf("unexpected employer history %v", history)
	}
	if err := pool.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestPostgresRepository_ApplicantAvatarURL(t *testing.T) {
	tests := []struct {
		name      string
		byVacancy bool
		avatarKey string
		wantURL   string
	}{
		{
			name:      "vacancy with avatar",
			byVacancy: true,
			avatarKey: "avatars/12/photo",
			wantURL:   "/api/seekers/12/avatar",
		},
		{
			name:      "vacancy without avatar",
			byVacancy: true,
		},
		{
			name:      "employer with avatar",
			avatarKey: "avatars/12/photo",
			wantURL:   "/api/seekers/12/avatar",
		},
		{
			name: "employer without avatar",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockPool, err := pgxmock.NewPool()
			if err != nil {
				t.Fatal(err)
			}
			defer mockPool.Close()

			repo := application.NewPostgresRepository(mockPool)
			now := time.Now()
			resumeID := int64(7)

			rows := pgxmock.NewRows([]string{
				"first_name", "last_name", "status",
				"applied_at", "resume_title",
				"application_id", "vacancy_id", "vacancy_title",
				"seeker_id", "resume_id", "cover_letter",
				"avatar_key", "updated_at", "vacancy_version", "status_history_id",
				"status_comment", "status_changed_at", "status_changed_by", "reason_code",
				"captured_at", "description", "experience", "education", "portfolio_url", "languages",
				"target_position", "city", "employment_type", "work_format", "work_schedule", "salary_from",
			}).AddRow(
				"Ivan", "Ivanov", models.ApplicationCreated,
				now, "Go dev",
				int64(5), int64(1), "Go dev",
				int64(12), &resumeID, nil,
				tt.avatarKey, now, 2, nil, nil, nil, nil, nil,
				now, "", "", "", nil, nil, nil, nil, nil, nil, nil, nil,
			)

			filter := `v.employer_id = \$1`
			if tt.byVacancy {
				filter = `a.vacancy_id = \$1`
			}
			mockPool.ExpectBeginTx(pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
			if tt.byVacancy {
				mockPool.ExpectQuery(`SELECT EXISTS.*vacancy_id = \$1 AND employer_id = \$2`).
					WithArgs(int64(1), int64(20)).
					WillReturnRows(pgxmock.NewRows([]string{"exists"}).AddRow(true))
			}
			mockPool.ExpectQuery(`SELECT COUNT\(\*\).*WHERE `+filter).
				WithArgs(int64(1), "", (*int64)(nil), (*time.Time)(nil), (*time.Time)(nil)).
				WillReturnRows(pgxmock.NewRows([]string{"count"}).AddRow(int64(8)))
			mockPool.ExpectQuery(`WHERE `+filter+`.*\(a.created_at, a.application_id\) < \(\$6, \$7::bigint\)\) ORDER BY a.created_at DESC, a.application_id DESC LIMIT \$8`).
				WithArgs(int64(1), "", (*int64)(nil), (*time.Time)(nil), (*time.Time)(nil), now, int64(9), 4).
				WillReturnRows(rows)
			mockPool.ExpectQuery(`FROM application_status_history WHERE application_id = ANY`).
				WithArgs([]int64{5}).WillReturnRows(pgxmock.NewRows([]string{"application_id"}))
			expectApplicantSnapshotCareer(mockPool, 5, "Go")
			mockPool.ExpectCommit()
			mockPool.ExpectRollback().WillReturnError(pgx.ErrTxClosed)

			var applicants []models.Applicant
			var total int64

			if tt.byVacancy {
				applicants, total, err = repo.ListVacancyApplicants(
					context.Background(), 20, 1, "", pagination.Params{Cursor: &pagination.Cursor{CreatedAt: now, ID: 9}, Limit: 4}, dto.ApplicantFilters{},
				)
			} else {
				applicants, total, err = repo.ListEmployerApplicants(
					context.Background(), 1, "", pagination.Params{Cursor: &pagination.Cursor{CreatedAt: now, ID: 9}, Limit: 4}, dto.ApplicantFilters{},
				)
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if total != 8 {
				t.Fatalf("total = %d, want 8", total)
			}

			if len(applicants) != 1 {
				t.Fatalf("expected 1 applicant, got %d", len(applicants))
			}

			app := applicants[0]

			if app.ApplicationID != 5 || app.Vacancy.VacancyVersion != 2 || !app.CreatedAt.Equal(now) || !app.UpdatedAt.Equal(now) || app.Resume.ResumeID == nil || *app.Resume.ResumeID != 7 {
				t.Fatalf("unexpected applicant IDs: %+v", app)
			}

			if tt.wantURL == "" {
				if app.Seeker.AvatarURL != nil {
					t.Errorf("expected nil avatar URL, got %q", *app.Seeker.AvatarURL)
				}
			} else {
				if app.Seeker.AvatarURL == nil {
					t.Fatal("expected avatar URL, got nil")
				}
				if *app.Seeker.AvatarURL != tt.wantURL {
					t.Errorf("got %q, want %q", *app.Seeker.AvatarURL, tt.wantURL)
				}
			}

			if err := mockPool.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func expectApplicantSnapshotCareer(pool pgxmock.PgxPoolIface, applicationID int64, skill string) {
	for _, table := range []string{"experience", "education", "skill", "project"} {
		rows := pgxmock.NewRows(nil)
		if table == "skill" {
			rows = pgxmock.NewRows([]string{"application_id", "name"}).AddRow(applicationID, skill)
		}
		pool.ExpectQuery("FROM application_snapshot_" + table).
			WithArgs([]int64{applicationID}).WillReturnRows(rows)
	}
}
