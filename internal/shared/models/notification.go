package models

import "time"

type Notification struct {
	ID            int64
	UserID        int64
	Type          string
	Title         string
	Text          string
	CreatedAt     time.Time
	ReadAt        *time.Time
	ApplicationID *int64
	VacancyID     *int64
}

type ApplicationIndicators struct {
	UnseenApplicationUpdatesCount int64
	NewApplicationsCount          int64
}

type NotificationEvent struct {
	Cursor    int64
	Item      *Notification
	Heartbeat bool
}

type ApplicationEvent struct {
	ID            int64
	RecipientID   int64
	Code          string
	VacancyTitle  string
	ApplicationID *int64
	VacancyID     *int64
	OccurredAt    time.Time
}
