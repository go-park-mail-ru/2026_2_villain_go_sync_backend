package application

import (
	"time"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/apperrors"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
)

type SeekerFilters struct {
	Query    string
	Statuses []models.ApplicationStatusValue
}

func StatusGroup(group string) ([]models.ApplicationStatusValue, error) {
	switch group {
	case "", "all":
		return nil, nil
	case "in_progress":
		return []models.ApplicationStatusValue{models.ApplicationCreated, models.ApplicationReviewing, models.ApplicationInterview}, nil
	case "completed":
		return []models.ApplicationStatusValue{models.ApplicationOffer, models.ApplicationRejected}, nil
	default:
		return nil, apperrors.ValidationError("invalid status_group")
	}
}

type ApplicantFilters struct {
	VacancyID   *int64
	AppliedFrom *time.Time
	AppliedTo   *time.Time
}

func NewApplicantFilters(vacancyID *int64, from, to string) (ApplicantFilters, error) {
	filters := ApplicantFilters{VacancyID: vacancyID}
	if vacancyID != nil && *vacancyID <= 0 {
		return filters, apperrors.ValidationError("invalid vacancy_id")
	}
	for _, date := range []struct {
		raw string
		dst **time.Time
	}{{from, &filters.AppliedFrom}, {to, &filters.AppliedTo}} {
		if date.raw == "" {
			continue
		}
		value, err := time.Parse(time.DateOnly, date.raw)
		if err != nil || value.Year() < 1 {
			return filters, apperrors.ValidationError("invalid application date, expected YYYY-MM-DD")
		}
		*date.dst = &value
	}
	if filters.AppliedFrom != nil && filters.AppliedTo != nil && filters.AppliedFrom.After(*filters.AppliedTo) {
		return filters, apperrors.ValidationError("applied_from exceeds applied_to")
	}
	return filters, nil
}
