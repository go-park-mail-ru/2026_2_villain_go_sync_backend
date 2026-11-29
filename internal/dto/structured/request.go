package structured

import (
	"fmt"
	"strings"
	"time"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/sanitizer"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
)

type ExperienceItem struct {
	CompanyName   *sanitizer.SafeString `json:"company_name"`
	PositionTitle *sanitizer.SafeString `json:"position_title"`
	StartedOn     *string               `json:"started_on"`
	EndedOn       *string               `json:"ended_on"`
	IsCurrent     bool                  `json:"is_current"`
	Achievements  *sanitizer.SafeString `json:"achievements"`
}

func (r ExperienceItem) model() models.ExperienceItem {
	return models.ExperienceItem{
		CompanyName:   sanitizer.Ptr(r.CompanyName),
		PositionTitle: sanitizer.Ptr(r.PositionTitle),
		StartedOn:     r.StartedOn,
		EndedOn:       r.EndedOn,
		IsCurrent:     r.IsCurrent,
		Achievements:  sanitizer.Ptr(r.Achievements),
	}
}

type EducationItem struct {
	RecordType     *sanitizer.SafeString `json:"record_type"`
	Institution    *sanitizer.SafeString `json:"institution"`
	CompletionYear *int16                `json:"completion_year"`
	Specialization *sanitizer.SafeString `json:"specialization"`
}

func (r EducationItem) model() models.EducationItem {
	return models.EducationItem{
		RecordType:     sanitizer.Ptr(r.RecordType),
		Institution:    sanitizer.Ptr(r.Institution),
		CompletionYear: r.CompletionYear,
		Specialization: sanitizer.Ptr(r.Specialization),
	}
}

type NamedItem struct {
	Name sanitizer.SafeString `json:"name"`
}

func (r NamedItem) model() models.NamedItem {
	return models.NamedItem{
		Name: strings.TrimSpace(r.Name.String()),
	}
}

type ProjectItem struct {
	Title       *sanitizer.SafeString `json:"title"`
	URL         *sanitizer.SafeString `json:"url"`
	Description *sanitizer.SafeString `json:"description"`
}

func (r ProjectItem) model() models.ProjectItem {
	return models.ProjectItem{
		Title:       sanitizer.Ptr(r.Title),
		URL:         sanitizer.Ptr(r.URL),
		Description: sanitizer.Ptr(r.Description),
	}
}

type CultureItem struct {
	Title            *sanitizer.SafeString `json:"title"`
	ShortDescription *sanitizer.SafeString `json:"short_description"`
	Description      *sanitizer.SafeString `json:"description"`
}

func (r CultureItem) model() models.CultureItem {
	return models.CultureItem{
		Title:            sanitizer.Ptr(r.Title),
		ShortDescription: sanitizer.Ptr(r.ShortDescription),
		Description:      sanitizer.Ptr(r.Description),
	}
}

type CareerDetails struct {
	ExperienceItems []ExperienceItem `json:"experience_items"`
	EducationItems  []EducationItem  `json:"education_items"`
	Skills          []NamedItem      `json:"skills"`
	Projects        []ProjectItem    `json:"projects"`
}

type CompanyDetails struct {
	Technologies []NamedItem   `json:"technologies"`
	Culture      []CultureItem `json:"culture"`
}

func (r CareerDetails) Model(seekerProfile bool) (models.CareerDetails, error) {
	details := models.CareerDetails{
		ExperienceItems: convert(r.ExperienceItems, ExperienceItem.model),
		EducationItems:  convert(r.EducationItems, EducationItem.model),
		Skills:          convert(r.Skills, NamedItem.model),
		Projects:        convert(r.Projects, ProjectItem.model),
	}
	if err := ValidateCareerDetails(details, seekerProfile); err != nil {
		return models.CareerDetails{}, err
	}
	return details, nil
}

func ValidateCareerDetails(details models.CareerDetails, seekerProfile bool) error {
	if len(details.ExperienceItems) > 10 || len(details.EducationItems) > 10 || len(details.Projects) > 5 {
		return fmt.Errorf("at most 10 experience items, 10 education items and 5 projects are allowed")
	}
	for i, item := range details.ExperienceItems {
		if seekerProfile && (trimmed(item.CompanyName) == "" || trimmed(item.PositionTitle) == "") {
			return fmt.Errorf("experience_items[%d] requires company_name and position_title", i)
		}
		if err := validateDates(item.StartedOn, item.EndedOn, item.IsCurrent); err != nil {
			return fmt.Errorf("experience_items[%d]: %w", i, err)
		}
	}
	for i, item := range details.Projects {
		if trimmed(item.Title) == "" && trimmed(item.URL) == "" && trimmed(item.Description) == "" {
			return fmt.Errorf("projects[%d] must have a title, url or description", i)
		}
	}
	if err := validateNamedItems(details.Skills); err != nil {
		return fmt.Errorf("skills: %w", err)
	}
	return nil
}

func trimmed(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}

func (r CompanyDetails) Model() (models.CompanyDetails, error) {
	details := models.CompanyDetails{
		Technologies: convert(r.Technologies, NamedItem.model),
		Culture:      convert(r.Culture, CultureItem.model),
	}
	if err := ValidateCompanyDetails(details); err != nil {
		return models.CompanyDetails{}, err
	}
	return details, nil
}

func ValidateCompanyDetails(details models.CompanyDetails) error {
	if len(details.Culture) > 2 {
		return fmt.Errorf("at most 2 culture items are allowed")
	}
	if err := validateNamedItems(details.Technologies); err != nil {
		return fmt.Errorf("technologies: %w", err)
	}
	return nil
}

func convert[T, U any](items []T, model func(T) U) []U {
	if items == nil {
		return nil
	}
	result := make([]U, len(items))
	for i, item := range items {
		result[i] = model(item)
	}
	return result
}

func validateNamedItems(items []models.NamedItem) error {
	seen := make(map[string]struct{}, len(items))
	for i, item := range items {
		key := strings.ToLower(item.Name)
		if key == "" {
			return fmt.Errorf("item %d has an empty name", i)
		}
		if _, exists := seen[key]; exists {
			return fmt.Errorf("item %d has a duplicate name", i)
		}
		seen[key] = struct{}{}
	}
	return nil
}

func validateDates(startedOn, endedOn *string, current bool) error {
	if current && endedOn != nil {
		return fmt.Errorf("a current position cannot have ended_on")
	}
	var start, end time.Time
	var err error
	if startedOn != nil {
		start, err = time.Parse(time.DateOnly, *startedOn)
		if err != nil || start.Year() < 1 {
			return fmt.Errorf("started_on must be a date in YYYY-MM-DD format")
		}
	}
	if endedOn != nil {
		end, err = time.Parse(time.DateOnly, *endedOn)
		if err != nil || end.Year() < 1 {
			return fmt.Errorf("ended_on must be a date in YYYY-MM-DD format")
		}
		if startedOn != nil && end.Before(start) {
			return fmt.Errorf("ended_on must not precede started_on")
		}
	}
	return nil
}
