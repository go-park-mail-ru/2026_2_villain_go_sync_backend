package application

import (
	"context"
	"errors"
	"testing"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
)

type testOutbox struct {
	events    []models.ApplicationEvent
	offline   bool
	ackFailed bool
	sent      []int64
}

func (q *testOutbox) PendingEvents(context.Context, int) ([]models.ApplicationEvent, error) {
	return q.events, nil
}

func (q *testOutbox) Publish(_ context.Context, e models.ApplicationEvent) error {
	if q.offline {
		return errors.New("notification offline")
	}
	q.sent = append(q.sent, e.ID)
	return nil
}

func (q *testOutbox) AcknowledgeEvent(_ context.Context, id int64) error {
	if q.ackFailed || id != q.events[0].ID {
		return errors.New("ack failed")
	}
	q.events = q.events[1:]
	return nil
}

func TestDispatcherRetriesOnlyUnacknowledgedEvents(t *testing.T) {
	q := &testOutbox{events: []models.ApplicationEvent{{ID: 7}, {ID: 8}}, offline: true}
	worker := Dispatcher{Queue: q, Publisher: q}
	if n, err := worker.Dispatch(t.Context()); err == nil || n != 0 || len(q.events) != 2 {
		t.Fatal("lost event during downtime")
	}
	q.offline = false
	q.ackFailed = true
	if n, err := worker.Dispatch(t.Context()); err == nil || n != 0 || len(q.events) != 2 {
		t.Fatal("lost unacknowledged event")
	}
	q.ackFailed = false
	if n, err := worker.Dispatch(t.Context()); err != nil || n != 2 || len(q.events) != 0 {
		t.Fatal("retry failed", err)
	}
	if len(q.sent) != 3 || q.sent[0] != 7 || q.sent[1] != 7 || q.sent[2] != 8 {
		t.Fatalf("unexpected dispatch order %v", q.sent)
	}
}
