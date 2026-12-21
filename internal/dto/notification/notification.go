package notification

import (
	"time"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/pagination"
)

type NotificationResponse struct {
	ID            int64      `json:"id"`
	UserID        int64      `json:"user_id"`
	Type          string     `json:"type"`
	Title         string     `json:"title"`
	Text          string     `json:"text"`
	CreatedAt     time.Time  `json:"created_at"`
	ReadAt        *time.Time `json:"read_at"`
	ApplicationID *int64     `json:"application_id"`
	VacancyID     *int64     `json:"vacancy_id"`
}

type UnreadCountResponse struct {
	UnreadCount int64 `json:"unread_count"`
}

type IndicatorsResponse struct {
	UnreadNotificationsCount      int64 `json:"unread_notifications_count"`
	UnseenApplicationUpdatesCount int64 `json:"unseen_application_updates_count"`
	NewApplicationsCount          int64 `json:"new_applications_count"`
}

type NotificationPage struct {
	Items       []NotificationResponse `json:"items"`
	Pagination  pagination.Metadata    `json:"pagination"`
	ReadThrough int64                  `json:"read_through"`
}
