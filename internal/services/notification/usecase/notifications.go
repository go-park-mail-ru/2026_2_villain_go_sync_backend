package notification

import (
	"context"
	"time"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/apperrors"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/pagination"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
)

type NotificationRepository interface {
	ListNotifications(context.Context, int64, pagination.Params) ([]models.Notification, int64, int64, error)
	UnreadCount(context.Context, int64) (int64, error)
	Publish(context.Context, models.ApplicationEvent) error
	MarkRead(context.Context, int64, int64) error
	MarkAllRead(context.Context, int64, *int64) (time.Time, error)
	Dismiss(context.Context, int64, int64) error
	StreamStart(context.Context, int64) (int64, time.Time, error)
	NotificationsAfter(context.Context, int64, int64, int) ([]models.Notification, error)
}

type NotificationSource interface {
	Subscribe(int64) (<-chan struct{}, func())
}

type NotificationUsecase struct {
	repo   NotificationRepository
	source NotificationSource
}

func NewNotificationUsecase(repo NotificationRepository, source NotificationSource) *NotificationUsecase {
	return &NotificationUsecase{repo: repo, source: source}
}

func (u *NotificationUsecase) List(ctx context.Context, userID int64, params pagination.Params) (pagination.Response[models.Notification], int64, error) {
	items, total, through, err := u.repo.ListNotifications(ctx, userID, params.WithLookahead())
	if err != nil {
		return pagination.Response[models.Notification]{}, 0, err
	}
	page, err := pagination.NewPage(items, params.Limit, total, func(n models.Notification) pagination.Cursor {
		return pagination.Cursor{CreatedAt: n.CreatedAt, ID: n.ID}
	})
	return page, through, err
}

func (u *NotificationUsecase) UnreadCount(ctx context.Context, userID int64) (int64, error) {
	return u.repo.UnreadCount(ctx, userID)
}

func (u *NotificationUsecase) MarkRead(ctx context.Context, userID, id int64) error {
	if id <= 0 {
		return apperrors.ErrInvalidInput
	}
	return u.repo.MarkRead(ctx, userID, id)
}

func (u *NotificationUsecase) MarkAllRead(ctx context.Context, userID int64, through *int64) (time.Time, error) {
	if through != nil && *through < 0 {
		return time.Time{}, apperrors.ErrInvalidInput
	}
	return u.repo.MarkAllRead(ctx, userID, through)
}

func (u *NotificationUsecase) Dismiss(ctx context.Context, userID, id int64) error {
	if id <= 0 {
		return apperrors.ErrInvalidInput
	}
	return u.repo.Dismiss(ctx, userID, id)
}

func (u *NotificationUsecase) Publish(ctx context.Context, event models.ApplicationEvent) error {
	if event.ID <= 0 || event.RecipientID <= 0 || event.OccurredAt.IsZero() || (event.ApplicationID == nil) != (event.VacancyID == nil) {
		return apperrors.ErrInvalidInput
	}
	switch event.Code {
	case "application_created", "application_viewed", "application_interview", "application_offer", "application_rejected", "vacancy_unavailable":
		return u.repo.Publish(ctx, event)
	default:
		return apperrors.ErrInvalidInput
	}
}

func (u *NotificationUsecase) Watch(ctx context.Context, userID int64, send func(models.NotificationEvent) error) error {
	const batchSize = 50
	events, unsubscribe := u.source.Subscribe(userID)
	defer unsubscribe()
	cursor, connectedAt, err := u.repo.StreamStart(ctx, userID)
	if err != nil {
		return err
	}

	if err = send(models.NotificationEvent{Cursor: cursor}); err != nil {
		return err
	}
	tick := time.NewTicker(15 * time.Second)
	defer tick.Stop()
	changed := false
	for {
		items, err := u.repo.NotificationsAfter(ctx, userID, cursor, batchSize)
		if err != nil {
			return err
		}
		if changed && len(items) == 0 {
			if err := send(models.NotificationEvent{Cursor: cursor}); err != nil {
				return err
			}
		}
		changed = false
		for i := range items {
			cursor = items[i].ID
			event := models.NotificationEvent{Cursor: cursor}
			if !items[i].CreatedAt.Before(connectedAt) && items[i].ReadAt == nil && items[i].ApplicationID != nil {
				event.Item = &items[i]
			}
			if err := send(event); err != nil {
				return err
			}
		}
		if len(items) == batchSize {
			continue
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-events:
			changed = true
		case <-tick.C:
			if err := send(models.NotificationEvent{Cursor: cursor, Heartbeat: true}); err != nil {
				return err
			}
		}
	}
}
