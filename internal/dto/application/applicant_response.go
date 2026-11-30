package application

import (
	"time"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/resume"
)

type ApplicantResponse struct {
	ApplicationID   int64                       `json:"application_id"`
	CoverLetter     *string                     `json:"cover_letter"`
	AppliedAt       time.Time                   `json:"applied_at"`
	CreatedAt       time.Time                   `json:"created_at"`
	UpdatedAt       time.Time                   `json:"updated_at"`
	SeekerID        int64                       `json:"seeker_id"`
	FirstName       string                      `json:"first_name"`
	LastName        string                      `json:"last_name"`
	AvatarURL       *string                     `json:"avatar_url"`
	VacancyID       int64                       `json:"vacancy_id"`
	VacancyTitle    string                      `json:"vacancy_title"`
	VacancyVersion  int                         `json:"vacancy_version"`
	ResumeID        *int64                      `json:"resume_id"`
	ResumeSnapshot  *ResumeSnapshotResponse     `json:"resume_snapshot,omitempty"`
	ResumeTitle     string                      `json:"resume_title"`
	Status          string                      `json:"status"`
	StatusHistory   []ApplicationStatusResponse `json:"status_history"`
	StatusHistoryID *int64                      `json:"status_history_id"`
	StatusComment   *string                     `json:"status_comment"`
	StatusChangedAt *time.Time                  `json:"status_changed_at"`
	StatusChangedBy *int64                      `json:"status_changed_by"`
	ReasonCode      *string                     `json:"reason_code"`
}

type ResumeSnapshotResponse struct {
	CapturedAt time.Time `json:"captured_at"`
	resume.ResumeDetailsResponse
}
