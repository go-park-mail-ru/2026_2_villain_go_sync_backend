package notification

import (
	"errors"
	"testing"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/apperrors"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/pagination"
	"github.com/jackc/pgx/v5"
	"github.com/pashagolub/pgxmock/v5"
)

func TestNotificationListenerIsolation(t *testing.T) {
	l := NewNotificationListener()
	first, remove := l.Subscribe(9)
	second, closeSecond := l.Subscribe(9)
	defer closeSecond()
	other, closeOther := l.Subscribe(10)
	defer closeOther()
	l.notify(9)
	l.notify(9)
	if len(first) != 1 || len(second) != 1 || len(other) != 0 {
		t.Fatal("wrong subscribers")
	}
	remove()
	<-first
	l.notify(9)
	if len(first) != 0 {
		t.Fatal("disconnected listener got event")
	}
}

func TestNotificationStoreErrors(t *testing.T) {
	pool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	repo := NewPostgresRepository(pool)
	ctx := t.Context()
	failure := errors.New("unavailable")
	pool.ExpectBeginTx(pgx.TxOptions{IsoLevel: "repeatable read", AccessMode: "read only"})
	pool.ExpectQuery("SELECT count").WithArgs(int64(7)).WillReturnError(failure)
	pool.ExpectRollback()
	pool.ExpectRollback()
	if _, _, _, err = repo.ListNotifications(ctx, 7, pagination.Params{Limit: 10}); !errors.Is(err, failure) {
		t.Fatalf("list %v", err)
	}
	pool.ExpectQuery("SELECT count").WithArgs(int64(7)).WillReturnError(failure)
	if _, err = repo.UnreadCount(ctx, 7); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	pool.ExpectQuery("WITH marked").WithArgs(int64(7), int64(33)).WillReturnRows(pgxmock.NewRows([]string{"exists"}).AddRow(false))
	if err = repo.MarkRead(ctx, 7, 33); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatal(err)
	}
	pool.ExpectQuery("WITH marked").WithArgs(int64(7), pgxmock.AnyArg()).WillReturnError(failure)
	if _, err = repo.MarkAllRead(ctx, 7, nil); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	pool.ExpectQuery("SELECT .*notification_id").WithArgs(int64(7), int64(30), 50).WillReturnError(failure)
	if _, err = repo.NotificationsAfter(ctx, 7, 30, 50); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	if err = pool.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
