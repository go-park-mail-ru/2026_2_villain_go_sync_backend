package notification

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/apperrors"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/pagination"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
)

type notificationStore struct {
	NotificationRepository
	err      error
	afterErr error
	stopped  bool
	baseline int64
	old      bool
}

func (s *notificationStore) Subscribe(int64) (<-chan struct{}, func()) {
	return nil, func() { s.stopped = true }
}

func (s *notificationStore) ListNotifications(_ context.Context, id int64, p pagination.Params) ([]models.Notification, int64, int64, error) {
	if id != 5 || p.Limit != 2 {
		return nil, 0, 0, errors.New("wrong pagination or identity")
	}
	now := time.Now()
	return []models.Notification{{ID: 8, CreatedAt: now}, {ID: 7, CreatedAt: now}}, 2, 8, s.err
}

func (s *notificationStore) StreamStart(context.Context, int64) (int64, time.Time, error) {
	return s.baseline, time.Now(), s.err
}

func (s *notificationStore) NotificationsAfter(_ context.Context, userID, after int64, _ int) ([]models.Notification, error) {
	if userID != 5 {
		return nil, errors.New("wrong user")
	}
	var items []models.Notification
	for id := after + 1; id <= 9; id++ {
		at := time.Now()
		if s.old {
			at = at.Add(-time.Hour)
		}
		items = append(items, models.Notification{ID: id, UserID: userID, CreatedAt: at, ApplicationID: new(int64(1))})
	}
	return items, s.afterErr
}

func TestNotificationListAndValidation(t *testing.T) {
	store := new(notificationStore)
	uc := NewNotificationUsecase(store, store)
	ctx := t.Context()
	page, through, err := uc.List(ctx, 5, pagination.Params{Limit: 1})
	if err != nil || through != 8 || len(page.Items) != 1 || page.Pagination.Total != 2 || page.Pagination.NextCursor == nil {
		t.Fatalf("page %+v: %v", page, err)
	}
	params, err := pagination.NewParams(nil, page.Pagination.NextCursor)
	if err != nil || params.Cursor.ID != 8 {
		t.Fatalf("cursor %+v: %v", params, err)
	}
	store.err = errors.New("database unavailable")
	if _, _, err = uc.List(ctx, 5, pagination.Params{Limit: 1}); !errors.Is(err, store.err) {
		t.Fatalf("list error %v", err)
	}
	for _, err = range []error{
		uc.MarkRead(ctx, 5, 0),
		uc.Dismiss(ctx, 5, -1),
		uc.Publish(ctx, models.ApplicationEvent{}),
	} {
		if !errors.Is(err, apperrors.ErrInvalidInput) {
			t.Fatalf("validation: %v", err)
		}
	}
}

func TestNotificationWatch(t *testing.T) {
	failure := errors.New("disconnected")
	for _, name := range []string{"initial", "online", "delayed", "lookup failure", "fetch failure", "send failure"} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			store := new(notificationStore)
			cursor := int64(7)
			store.baseline = cursor
			want := context.Canceled
			switch name {
			case "initial":
				store.baseline = 9
			case "delayed":
				store.old = true
			case "lookup failure":
				store.err = failure
				want = failure
			case "fetch failure":
				store.afterErr = failure
				want = failure
			case "send failure":
				want = failure
			}
			count := 0
			err := NewNotificationUsecase(store, store).Watch(ctx, 5, func(event models.NotificationEvent) error {
				id, item := event.Cursor, event.Item
				if item != nil {
					count++
					if item.UserID != 5 || item.ID != id || id != cursor+int64(count) {
						t.Fatalf("event %+v", item)
					}
					if name == "send failure" {
						return failure
					}
				}
				if id == 9 {
					cancel()
				}
				return nil
			})
			if !errors.Is(err, want) || !store.stopped || (name == "online" && count != 2) || ((name == "initial" || name == "delayed") && count != 0) {
				t.Fatalf("watch: count %d stopped %v error %v", count, store.stopped, err)
			}
		})
	}
}

func TestApplicationEventValidCode(t *testing.T) {
	for _, code := range []string{
		models.ApplicationCreatedCode, models.ApplicationViewedCode,
		models.ApplicationInterviewCode, models.ApplicationOfferCode,
		models.ApplicationRejectedCode, models.VacancyUnavailableCode,
	} {
		if !(models.ApplicationEvent{Code: code}).ValidCode() {
			t.Errorf("code %q is invalid", code)
		}
	}
	if (models.ApplicationEvent{Code: "unsupported"}).ValidCode() {
		t.Fatal("unsupported code is valid")
	}
}
