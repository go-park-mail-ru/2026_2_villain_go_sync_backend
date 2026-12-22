package notification

import (
	"context"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

type NotificationListener struct {
	mu    sync.Mutex
	users map[int64]map[chan struct{}]struct{}
}

func NewNotificationListener() *NotificationListener {
	return &NotificationListener{users: make(map[int64]map[chan struct{}]struct{})}
}

func (l *NotificationListener) Subscribe(userID int64) (<-chan struct{}, func()) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.users[userID] == nil {
		l.users[userID] = make(map[chan struct{}]struct{})
	}
	ch := make(chan struct{}, 1)
	l.users[userID][ch] = struct{}{}
	return ch, func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		delete(l.users[userID], ch)
		if len(l.users[userID]) == 0 {
			delete(l.users, userID)
		}
	}
}

func (l *NotificationListener) notify(userID int64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for ch := range l.users[userID] {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

func (l *NotificationListener) Run(ctx context.Context, dsn string) {
	for ctx.Err() == nil {
		if err := l.listen(ctx, dsn); err != nil && ctx.Err() == nil {
			slog.Warn("notification listener disconnected, retrying", "error_type", "postgres")
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}

func (l *NotificationListener) listen(ctx context.Context, dsn string) error {
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return err
	}
	defer conn.Close(context.Background())
	if _, err = conn.Exec(ctx, "LISTEN hirenoon_notifications"); err != nil {
		return err
	}
	for {
		event, err := conn.WaitForNotification(ctx)
		if err != nil {
			return err
		}
		id, err := strconv.ParseInt(event.Payload, 10, 64)
		if err == nil && id > 0 {
			l.notify(id)
		}
	}
}
