package models

import "time"

const (
	ApplicationCreatedCode   = "application_created"
	ApplicationViewedCode    = "application_viewed"
	ApplicationInterviewCode = "application_interview"
	ApplicationOfferCode     = "application_offer"
	ApplicationRejectedCode  = "application_rejected"
	VacancyUnavailableCode   = "vacancy_unavailable"
)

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

func (e ApplicationEvent) ValidCode() bool {
	switch e.Code {
	case ApplicationCreatedCode, ApplicationViewedCode, ApplicationInterviewCode,
		ApplicationOfferCode, ApplicationRejectedCode, VacancyUnavailableCode:
		return true
	default:
		return false
	}
}
