package application

import (
	"context"
	"log/slog"
	"time"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/apperrors"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
)

type ViewRepository interface {
	Indicators(context.Context, int64, models.Role) (models.ApplicationIndicators, error)
	MarkApplicationSeen(context.Context, int64, models.Role, int64, *time.Time) error
}

type Views struct{ repo ViewRepository }

func NewViews(repo ViewRepository) *Views {
	return &Views{repo: repo}
}

func (u *Views) Indicators(ctx context.Context, userID int64, role models.Role) (models.ApplicationIndicators, error) {
	return u.repo.Indicators(ctx, userID, role)
}

func (u *Views) MarkApplicationSeen(ctx context.Context, userID int64, role models.Role, id int64, through *time.Time) error {
	if id <= 0 {
		return apperrors.ErrInvalidInput
	}
	return u.repo.MarkApplicationSeen(ctx, userID, role, id, through)
}

type EventQueue interface {
	PendingEvents(context.Context, int) ([]models.ApplicationEvent, error)
	AcknowledgeEvent(context.Context, int64) error
}

type EventPublisher interface {
	Publish(context.Context, models.ApplicationEvent) error
}

type Dispatcher struct {
	queue     EventQueue
	publisher EventPublisher
}

const (
	eventBatchSize       = 50
	dispatchPollInterval = 500 * time.Millisecond
	dispatchRetryDelay   = 3 * time.Second
)

func NewDispatcher(queue EventQueue, publisher EventPublisher) *Dispatcher {
	return &Dispatcher{queue: queue, publisher: publisher}
}

func (d Dispatcher) Dispatch(ctx context.Context) (int, error) {
	events, err := d.queue.PendingEvents(ctx, eventBatchSize)
	if err != nil {
		return 0, err
	}
	for i, event := range events {
		sendCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		err = d.publisher.Publish(sendCtx, event)
		cancel()
		if err != nil {
			return i, err
		}
		if err = d.queue.AcknowledgeEvent(ctx, event.ID); err != nil {
			return i, err
		}
	}
	return len(events), nil
}

func (d Dispatcher) Run(ctx context.Context) {
	for ctx.Err() == nil {
		n, err := d.Dispatch(ctx)
		delay := dispatchPollInterval
		if err != nil && ctx.Err() == nil {
			slog.Warn("notification dispatch failed, retrying")
			delay = dispatchRetryDelay
		} else if n == eventBatchSize {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}
