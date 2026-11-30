package vacancy

import (
	"math"
	"slices"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/apperrors"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
)

type CatalogFilters struct {
	CategoryNames   []string
	EmployerID      int64
	CategoryIDs     []int64
	WorkFormats     []string
	EmploymentTypes []string
	WorkSchedules   []string
	Experience      []string
	SalaryFrom      *float64
	SalaryTo        *float64
	Currency        models.Currency
	Cities          []string
}

func (f CatalogFilters) Validate() error {
	if f.EmployerID < 0 {
		return apperrors.ValidationError("invalid employer_id")
	}
	for _, id := range f.CategoryIDs {
		if id <= 0 {
			return apperrors.ValidationError("invalid category_id")
		}
	}
	if !validOptions[models.WorkFormat](f.WorkFormats) || !validOptions[models.EmploymentType](f.EmploymentTypes) ||
		!validOptions[models.WorkSchedule](f.WorkSchedules) || !validOptions[models.ExperienceLevel](f.Experience) {
		return apperrors.ValidationError("invalid vacancy filter")
	}
	for _, amount := range []*float64{f.SalaryFrom, f.SalaryTo} {
		if amount != nil && (*amount < 0 || math.IsNaN(*amount) || math.IsInf(*amount, 0)) {
			return apperrors.ValidationError("invalid salary range")
		}
	}
	if f.SalaryFrom != nil && f.SalaryTo != nil && *f.SalaryFrom > *f.SalaryTo {
		return apperrors.ValidationError("salary_from exceeds salary_to")
	}
	if f.Currency != "" && !f.Currency.IsValid() {
		return apperrors.ValidationError("invalid currency")
	}
	return nil
}

func validOptions[T interface {
	~string
	IsValid() bool
}](values []string) bool {
	for _, value := range values {
		if !T(value).IsValid() {
			return false
		}
	}
	return true
}

const (
	ApplicationsNew  = "new"
	ApplicationsNone = "none"
	DeadlineSoon     = "soon"
	DeadlineNone     = "none"
)

type EmployerFilters struct {
	Query        string
	Applications []string
	Deadline     []string
}

func (f EmployerFilters) Validate() error {
	for _, value := range f.Applications {
		if !slices.Contains([]string{ApplicationsNew, ApplicationsNone}, value) {
			return apperrors.ValidationError("invalid applications filter")
		}
	}
	for _, value := range f.Deadline {
		if !slices.Contains([]string{DeadlineSoon, DeadlineNone}, value) {
			return apperrors.ValidationError("invalid deadline filter")
		}
	}
	return nil
}
