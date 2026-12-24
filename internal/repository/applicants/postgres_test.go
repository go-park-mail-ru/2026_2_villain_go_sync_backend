package applicants

import (
	"context"
	"os"
	"slices"
	"testing"

	dto "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/application"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/pagination"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"github.com/jackc/pgx/v5"
)

func TestEmployerApplicantsPostgres(t *testing.T) {
	dsn := os.Getenv("HIRENOON_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set HIRENOON_TEST_DATABASE_URL to a migrated test database")
	}
	ctx := t.Context()
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(context.Background())

	// Use the migrated column types, with all fixtures confined to this session.
	_, err = conn.Exec(ctx, `
		SET search_path = pg_temp;
		CREATE TEMP TABLE application AS TABLE public.application WITH NO DATA;
		CREATE TEMP TABLE vacancy AS TABLE public.vacancy WITH NO DATA;
		CREATE TEMP TABLE vacancy_history AS TABLE public.vacancy_history WITH NO DATA;
		CREATE TEMP TABLE seeker_profile AS TABLE public.seeker_profile WITH NO DATA;
		CREATE TEMP TABLE application_resume_snapshot AS TABLE public.application_resume_snapshot WITH NO DATA;
		CREATE TEMP TABLE application_status_history AS TABLE public.application_status_history WITH NO DATA;
		CREATE TEMP TABLE application_snapshot_skill AS TABLE public.application_snapshot_skill WITH NO DATA;
		CREATE TEMP TABLE application_snapshot_experience AS TABLE public.application_snapshot_experience WITH NO DATA;
		CREATE TEMP TABLE application_snapshot_education AS TABLE public.application_snapshot_education WITH NO DATA;
		CREATE TEMP TABLE application_snapshot_project AS TABLE public.application_snapshot_project WITH NO DATA;

		INSERT INTO vacancy (vacancy_id, employer_id) VALUES (10, 1), (20, 1), (30, 2);
		INSERT INTO vacancy_history (vacancy_id, version, title) VALUES
			(10, 1, 'Developer'), (10, 2, 'Designer'), (20, 1, 'QA'), (30, 1, 'Developer');
		INSERT INTO seeker_profile (user_id, first_name, last_name) VALUES
			(1, 'Anna', 'Smith'), (2, 'Alex', 'Brown'), (3, 'John', 'Doe'), (4, 'Joe', 'Hill');
		INSERT INTO application (application_id, vacancy_id, vacancy_version, seeker_id, created_at, updated_at) VALUES
			(1, 10, 1, 3, '2026-01-01 23:59Z', now()),
			(2, 10, 1, 1, '2026-01-02 00:00Z', now()),
			(3, 10, 1, 2, '2026-01-02 00:00Z', now()),
			(4, 20, 1, 1, '2026-01-02 09:00Z', now()),
			(5, 10, 1, 4, '2026-01-03 00:00Z', now()),
			(6, 30, 1, 1, '2026-01-02 12:00Z', now());
		INSERT INTO application_resume_snapshot (application_id, title, target_position, captured_at)
			SELECT application_id, 'CV ' || application_id, 'Backend', created_at FROM application;
		INSERT INTO application_status_history (status_history_id, application_id, status, changed_at) VALUES
			(7, 3, 'reviewing', '2026-01-03 12:00Z'),
			(8, 3, 'interview', '2026-01-03 12:00Z'),
			(9, 3, 'created', '2026-01-02 00:00Z');
	`)
	if err != nil {
		t.Fatal(err)
	}
	vacancy := int64(10)
	filters, err := dto.NewApplicantFilters(&vacancy, "2026-01-02", "2026-01-02")
	if err != nil {
		t.Fatal(err)
	}
	cursor := func(id int64) *pagination.Cursor {
		return &pagination.Cursor{ID: id, CreatedAt: *filters.AppliedFrom}
	}
	for _, tc := range []struct {
		name, search, sort string
		cursor             *pagination.Cursor
		filters            dto.ApplicantFilters
		want               []int64
		total              int64
	}{
		{"employer only", "", "", nil, dto.ApplicantFilters{}, []int64{5, 4}, 5},
		{"filtered newest", "  ", "", nil, filters, []int64{3, 2}, 2},
		{"filtered oldest", "", pagination.SortOldest, nil, filters, []int64{2, 3}, 2},
		{"next newest", "", pagination.SortNewest, cursor(3), filters, []int64{2}, 2},
		{"next oldest", "", pagination.SortOldest, cursor(2), filters, []int64{3}, 2},
		{"end", "", "", cursor(2), filters, nil, 2},
		{"name", " aNNa smIth ", "", nil, filters, []int64{2}, 1},
		{"submitted version", "developer", "", nil, filters, []int64{3, 2}, 2},
		{"later version", "designer", "", nil, filters, nil, 0},
		{"resume", "cv 3", "", nil, filters, []int64{3}, 1},
		{"position", "BACKEND", pagination.SortOldest, cursor(2), filters, []int64{3}, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			params := pagination.Params{Sort: tc.sort, Cursor: tc.cursor, Limit: 2}
			items, total, err := ListEmployerApplicants(ctx, conn, 1, tc.search, params, tc.filters)
			if err != nil {
				t.Fatal(err)
			}
			var ids []int64
			for _, item := range items {
				ids = append(ids, item.ApplicationID)
				if item.ApplicationID == 3 {
					if item.Status.Value != models.ApplicationInterview || item.Status.StatusHistoryID == nil || *item.Status.StatusHistoryID != 8 {
						t.Errorf("latest status = %+v", item.Status)
					}
				} else if item.Status.Value != models.ApplicationCreated || item.Status.StatusHistoryID != nil {
					t.Errorf("default status = %+v", item.Status)
				}
			}
			if !slices.Equal(ids, tc.want) || total != tc.total {
				t.Fatalf("got ids %v, total %d, want %v, total %d", ids, total, tc.want, tc.total)
			}
		})
	}
}
