package application

import (
	"errors"
	"testing"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"github.com/pashagolub/pgxmock/v5"
)

func TestViewStoreErrors(t *testing.T) {
	pool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	repo := NewPostgresRepository(pool)
	ctx := t.Context()
	failure := errors.New("unavailable")
	pool.ExpectQuery("SELECT .*CASE WHEN").WithArgs(int64(7), models.RoleSeeker).WillReturnError(failure)
	if _, err = repo.Indicators(ctx, 7, models.RoleSeeker); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	pool.ExpectQuery("WITH owned").WithArgs(int64(33), models.RoleSeeker, int64(7), pgxmock.AnyArg()).WillReturnError(failure)
	if err = repo.MarkApplicationSeen(ctx, 7, models.RoleSeeker, 33, nil); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	if err = pool.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
