package resume

import (
	"time"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/structured"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
)

type ResumeResponse struct {
	ID        int       `json:"id"`
	SeekerID  int       `json:"seeker_id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	ResumeDetailsResponse
}

type ResumeDetailsResponse struct {
	Title          string   `json:"title"`
	Description    string   `json:"description"`
	Experience     string   `json:"experience"`
	Education      string   `json:"education"`
	PortfolioURL   *string  `json:"portfolio_url"`
	Languages      *string  `json:"languages"`
	TargetPosition *string  `json:"target_position"`
	City           *string  `json:"city"`
	EmploymentType *string  `json:"employment_type"`
	WorkFormat     *string  `json:"work_format"`
	WorkSchedule   *string  `json:"work_schedule"`
	SalaryFrom     *float64 `json:"salary_from"`
	structured.CareerDetailsResponse
}

func NewResumeResponse(r models.Resume) ResumeResponse {
	return ResumeResponse{
		ID:                    r.ID,
		SeekerID:              r.SeekerID,
		CreatedAt:             r.CreatedAt,
		UpdatedAt:             r.UpdatedAt,
		ResumeDetailsResponse: NewResumeDetailsResponse(r.Title, r.Content, r.Preferences, r.Career),
	}
}

func NewResumeDetailsResponse(title string, content models.ResumeContent, preferences models.ResumePreferences, career models.CareerDetails) ResumeDetailsResponse {
	return ResumeDetailsResponse{
		Title:                 title,
		Description:           content.Description,
		Experience:            content.Experience,
		Education:             content.Education,
		PortfolioURL:          content.PortfolioURL,
		Languages:             content.Languages,
		TargetPosition:        preferences.TargetPosition,
		City:                  preferences.City,
		EmploymentType:        (*string)(preferences.EmploymentType),
		WorkFormat:            (*string)(preferences.WorkFormat),
		WorkSchedule:          (*string)(preferences.WorkSchedule),
		SalaryFrom:            preferences.SalaryFrom,
		CareerDetailsResponse: structured.NewCareerDetailsResponse(career),
	}
}

func NewResumeListResponse(resumes []models.Resume) []ResumeResponse {
	result := make([]ResumeResponse, len(resumes))
	for i, r := range resumes {
		result[i] = NewResumeResponse(r)
	}
	return result
}
