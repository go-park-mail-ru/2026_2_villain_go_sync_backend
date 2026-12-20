package resume

import (
	"encoding/json"
	"errors"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/jsoncodec"
	"math"
	"strings"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/structured"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/sanitizer"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
)

type UpsertRequest struct {
	structured.CareerDetails
	Title          sanitizer.SafeString  `json:"title"`
	Description    sanitizer.SafeString  `json:"description"`
	Experience     sanitizer.SafeString  `json:"experience"`
	Education      sanitizer.SafeString  `json:"education"`
	TargetPosition sanitizer.SafeString  `json:"target_position"`
	City           *sanitizer.SafeString `json:"city"`
	EmploymentType *sanitizer.SafeString `json:"employment_type"`
	WorkFormat     *sanitizer.SafeString `json:"work_format"`
	WorkSchedule   *sanitizer.SafeString `json:"work_schedule"`
	SalaryFrom     json.RawMessage       `json:"salary_from"`
	PortfolioURL   *sanitizer.SafeString `json:"portfolio_url"`
	Languages      *sanitizer.SafeString `json:"languages"`
}

func (r UpsertRequest) Model() (models.Resume, error) {
	if err := ValidateRequired(r.Title.String(), r.TargetPosition.String()); err != nil {
		return models.Resume{}, err
	}
	targetPosition := strings.TrimSpace(r.TargetPosition.String())

	var salary *float64
	if r.SalaryFrom != nil {
		if err := jsoncodec.Unmarshal(r.SalaryFrom, &salary); err != nil {
			return models.Resume{}, errors.New("salary_from must be a number or null")
		}
		if err := ValidateSalary(salary); err != nil {
			return models.Resume{}, err
		}
	}
	details, err := r.CareerDetails.Model(false)
	if err != nil {
		return models.Resume{}, err
	}
	return models.Resume{
		Title:  r.Title.String(),
		Career: details,
		Content: models.ResumeContent{
			Description:  r.Description.String(),
			Experience:   r.Experience.String(),
			Education:    r.Education.String(),
			PortfolioURL: sanitizer.Ptr(r.PortfolioURL),
			Languages:    sanitizer.Ptr(r.Languages),
		},
		Preferences: models.ResumePreferences{
			TargetPosition: &targetPosition,
			City:           sanitizer.Ptr(r.City),
			EmploymentType: (*models.EmploymentType)(sanitizer.Ptr(r.EmploymentType)),
			WorkFormat:     (*models.WorkFormat)(sanitizer.Ptr(r.WorkFormat)),
			WorkSchedule:   (*models.WorkSchedule)(sanitizer.Ptr(r.WorkSchedule)),
			SalaryFrom:     salary,
		},
	}, nil
}

func ValidateRequired(title, targetPosition string) error {
	if strings.TrimSpace(title) == "" {
		return errors.New("title is required")
	}
	if strings.TrimSpace(targetPosition) == "" {
		return errors.New("target_position is required")
	}
	return nil
}

func ValidateSalary(salary *float64) error {
	if salary != nil && (math.IsNaN(*salary) || *salary < 0 || *salary > 9999999999.99) {
		return errors.New("salary_from is out of range")
	}
	return nil
}
