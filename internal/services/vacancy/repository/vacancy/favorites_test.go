package vacancy_test

import (
	"errors"
	"testing"
	"time"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/apperrors"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/pagination"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/vacancy/repository/vacancy"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pashagolub/pgxmock/v5"
)

func TestPostgresRepository_FavoriteMembership(t *testing.T) {
	pool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	const userID, vacancyID int64 = 10, 7
	repo := vacancy.NewPostgresRepository(pool)
	for _, affected := range []int64{1, 0} {
		pool.ExpectExec(`INSERT INTO favorite_vacancy \(user_id, vacancy_id\) VALUES \(\$1, \$2\) ON CONFLICT \(user_id, vacancy_id\) DO NOTHING$`).
			WithArgs(userID, vacancyID).WillReturnResult(pgxmock.NewResult("INSERT", affected))
		if err := repo.AddFavorite(t.Context(), userID, vacancyID); err != nil {
			t.Fatal(err)
		}
	}

	for _, affected := range []int64{1, 0} {
		pool.ExpectExec(`DELETE FROM favorite_vacancy WHERE user_id = \$1 AND vacancy_id = \$2$`).
			WithArgs(userID, vacancyID).WillReturnResult(pgxmock.NewResult("DELETE", affected))
		if err := repo.RemoveFavorite(t.Context(), userID, vacancyID); err != nil {
			t.Fatal(err)
		}
	}
	if err := pool.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestPostgresRepository_AddFavoriteForeignKeys(t *testing.T) {
	pool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	repo := vacancy.NewPostgresRepository(pool)

	for _, constraint := range []string{"favorite_vacancy_vacancy_fk", "favorite_vacancy_user_fk"} {
		pgErr := &pgconn.PgError{Code: "23503", ConstraintName: constraint}
		pool.ExpectExec("INSERT INTO favorite_vacancy").WithArgs(int64(10), int64(7)).WillReturnError(pgErr)
		want := error(pgErr)
		if constraint == "favorite_vacancy_vacancy_fk" {
			want = apperrors.ErrNotFound
		}
		if err := repo.AddFavorite(t.Context(), 10, 7); !errors.Is(err, want) {
			t.Fatalf("%s: got %v, want %v", constraint, err, want)
		}
	}
	if err := pool.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestPostgresRepository_ListFavorites(t *testing.T) {
	stamp := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	const membership = `JOIN favorite_vacancy AS f ON f.vacancy_id = v.vacancy_id`
	const eligibility = ` WHERE vh.version = \( SELECT MAX\(version\) FROM vacancy_history WHERE vacancy_id = v.vacancy_id \) AND f.user_id = \$1`
	for _, tc := range []struct {
		name   string
		cursor *pagination.Cursor
	}{
		{name: "first page"},
		{name: "cursor skips the previous item at the same timestamp", cursor: &pagination.Cursor{CreatedAt: stamp, ID: 8}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pool, err := pgxmock.NewPool()
			if err != nil {
				t.Fatal(err)
			}
			defer pool.Close()
			var cursorTime, cursorID any
			if tc.cursor != nil {
				cursorTime, cursorID = tc.cursor.CreatedAt, tc.cursor.ID
			}
			var body any
			if tc.cursor == nil {
				text := "test"
				body = &text
			}
			rows := pgxmock.NewRows([]string{
				"vacancy_id", "version", "employer_id", "company_name", "title", "description",
				"salary_from", "salary_to", "currency", "created_at", "logo_key", "responsibilities",
				"requirements", "updated_at", "changed_at", "apply_until", "offer", "experience_level",
				"employment_type", "work_format", "work_schedule", "work_hours", "city", "office_address", "categories", "is_favorite", "favorited_at", "body",
			}).AddRow(int64(7), 3, int64(11), "Studio", "Current title", "Body",
				nil, nil, models.CurrencyRUB, stamp.Add(-time.Hour), "", "", "", stamp, stamp,
				nil, nil, nil, nil, nil, nil, nil, nil, nil, []string{"Go"}, true, stamp, body)

			pool.ExpectBeginTx(pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
			pool.ExpectQuery(`SELECT COUNT\(\*\).*` + membership + eligibility + `$`).
				WithArgs(int64(10)).WillReturnRows(pgxmock.NewRows([]string{"count"}).AddRow(int64(2)))
			pool.ExpectQuery(`SELECT .*AS categories, TRUE AS is_favorite, f.created_at, n.body .*\s`+membership+
				` LEFT JOIN vacancy_note AS n ON n.user_id = f.user_id AND n.vacancy_id = f.vacancy_id`+eligibility+
				` AND \(\$2::timestamptz IS NULL OR \(f.created_at, f.vacancy_id\) < \(\$2, \$3::bigint\)\) ORDER BY f.created_at DESC, f.vacancy_id DESC LIMIT \$4$`).
				WithArgs(int64(10), cursorTime, cursorID, 2).WillReturnRows(rows).RowsWillBeClosed()
			pool.ExpectCommit()
			pool.ExpectRollback().WillReturnError(pgx.ErrTxClosed)

			items, total, err := vacancy.NewPostgresRepository(pool).ListFavorites(t.Context(), 10,
				pagination.Params{Limit: 2, Cursor: tc.cursor})
			if err != nil || len(items) != 1 || total != 2 {
				t.Fatalf("items = %v, total = %d, err = %v", items, total, err)
			}
			item := items[0]
			if tc.cursor == nil {
				if item.Note == nil || *item.Note != "test" {
					t.Fatal("missing note")
				}
			} else if item.Note != nil {
				t.Fatal("unexpected note")
			}
			if !item.Vacancy.IsFavorite || item.Vacancy.ID != 7 || item.Vacancy.Version != 3 || item.Vacancy.Title != "Current title" || !item.FavoritedAt.Equal(stamp) || item.Vacancy.CreatedAt.Equal(stamp) {
				t.Fatalf("unexpected favorite: %+v", item)
			}
			if err := pool.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestPostgresRepository_Notes(t *testing.T) {
	pool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	const userID, vacancyID int64 = 10, 7
	const upsert = `INSERT INTO vacancy_note .* SELECT user_id, vacancy_id, \$3 FROM favorite_vacancy WHERE user_id = \$1 AND vacancy_id = \$2 FOR KEY SHARE ON CONFLICT \(user_id, vacancy_id\) DO UPDATE SET body = EXCLUDED.body, updated_at = NOW\(\)$`
	repo := vacancy.NewPostgresRepository(pool)
	ctx := t.Context()
	const body = "test"
	pool.ExpectExec(upsert).WithArgs(userID, vacancyID, body).WillReturnResult(pgxmock.NewResult("INSERT", 1))
	if err := repo.UpsertNote(ctx, userID, vacancyID, body); err != nil {
		t.Fatal(err)
	}
	pool.ExpectExec(upsert).WithArgs(userID, vacancyID, body).WillReturnResult(pgxmock.NewResult("INSERT", 0))
	if err := repo.UpsertNote(ctx, userID, vacancyID, body); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("missing favorite: %v", err)
	}
	for _, affected := range []int64{1, 0} {
		pool.ExpectExec(`DELETE FROM vacancy_note WHERE user_id = \$1 AND vacancy_id = \$2$`).WithArgs(userID, vacancyID).WillReturnResult(pgxmock.NewResult("DELETE", affected))
		if err := repo.DeleteNote(ctx, userID, vacancyID); err != nil {
			t.Fatal(err)
		}
	}
	if err := pool.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
