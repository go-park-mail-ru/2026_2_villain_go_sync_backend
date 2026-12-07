package seekerrpc

import (
	"fmt"
	"math"
	"strings"

	seekerv1 "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/seeker/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
)

func CareerToProto(career models.CareerDetails) *seekerv1.CareerDetails {
	return &seekerv1.CareerDetails{
		ExperienceItems: mapItems(career.ExperienceItems, func(item models.ExperienceItem) *seekerv1.ExperienceItem {
			return &seekerv1.ExperienceItem{
				CompanyName:   item.CompanyName,
				PositionTitle: item.PositionTitle,
				StartedOn:     item.StartedOn,
				EndedOn:       item.EndedOn,
				IsCurrent:     item.IsCurrent,
				Achievements:  item.Achievements,
			}
		}),
		EducationItems: mapItems(career.EducationItems, func(item models.EducationItem) *seekerv1.EducationItem {
			var completionYear *int32
			if item.CompletionYear != nil {
				year := int32(*item.CompletionYear)
				completionYear = &year
			}
			return &seekerv1.EducationItem{
				RecordType:     item.RecordType,
				Institution:    item.Institution,
				CompletionYear: completionYear,
				Specialization: item.Specialization,
			}
		}),
		Skills: mapItems(career.Skills, func(item models.NamedItem) *seekerv1.Skill {
			return &seekerv1.Skill{Name: item.Name}
		}),
		Projects: mapItems(career.Projects, func(item models.ProjectItem) *seekerv1.ProjectItem {
			return &seekerv1.ProjectItem{Title: item.Title, Url: item.URL, Description: item.Description}
		}),
	}
}

func mapItems[T, U any](items []T, convert func(T) U) []U {
	if items == nil {
		return nil
	}
	result := make([]U, len(items))
	for i, item := range items {
		result[i] = convert(item)
	}
	return result
}

func CareerInputToProto(career models.CareerDetails) *seekerv1.CareerInput {
	details := CareerToProto(career)
	result := &seekerv1.CareerInput{}
	if career.ExperienceItems != nil {
		result.ExperienceItems = &seekerv1.ExperienceItems{Items: details.ExperienceItems}
	}
	if career.EducationItems != nil {
		result.EducationItems = &seekerv1.EducationItems{Items: details.EducationItems}
	}
	if career.Skills != nil {
		result.Skills = &seekerv1.Skills{Items: details.Skills}
	}
	if career.Projects != nil {
		result.Projects = &seekerv1.ProjectItems{Items: details.Projects}
	}
	return result
}

func CareerInputFromProto(input *seekerv1.CareerInput) (models.CareerDetails, error) {
	details := &seekerv1.CareerDetails{
		ExperienceItems: input.GetExperienceItems().GetItems(),
		EducationItems:  input.GetEducationItems().GetItems(),
		Skills:          input.GetSkills().GetItems(),
		Projects:        input.GetProjects().GetItems(),
	}
	for _, item := range details.EducationItems {
		if year := item.GetCompletionYear(); year < math.MinInt16 || year > math.MaxInt16 {
			return models.CareerDetails{}, fmt.Errorf("completion_year is out of range")
		}
	}
	result := careerFromProto(details)
	for i := range result.Skills {
		result.Skills[i].Name = strings.TrimSpace(result.Skills[i].Name)
	}
	if input.GetExperienceItems() != nil && result.ExperienceItems == nil {
		result.ExperienceItems = []models.ExperienceItem{}
	}
	if input.GetEducationItems() != nil && result.EducationItems == nil {
		result.EducationItems = []models.EducationItem{}
	}
	if input.GetSkills() != nil && result.Skills == nil {
		result.Skills = []models.NamedItem{}
	}
	if input.GetProjects() != nil && result.Projects == nil {
		result.Projects = []models.ProjectItem{}
	}
	return result, nil
}

func CareerResponseFromProto(details *seekerv1.CareerDetails) models.CareerDetails {
	result := careerFromProto(details)
	if result.ExperienceItems == nil {
		result.ExperienceItems = []models.ExperienceItem{}
	}
	if result.EducationItems == nil {
		result.EducationItems = []models.EducationItem{}
	}
	if result.Skills == nil {
		result.Skills = []models.NamedItem{}
	}
	if result.Projects == nil {
		result.Projects = []models.ProjectItem{}
	}
	return result
}

func careerFromProto(details *seekerv1.CareerDetails) models.CareerDetails {
	return models.CareerDetails{
		ExperienceItems: mapItems(details.GetExperienceItems(), func(item *seekerv1.ExperienceItem) models.ExperienceItem {
			if item == nil {
				return models.ExperienceItem{}
			}
			return models.ExperienceItem{CompanyName: item.CompanyName, PositionTitle: item.PositionTitle, StartedOn: item.StartedOn,
				EndedOn: item.EndedOn, IsCurrent: item.IsCurrent, Achievements: item.Achievements}
		}),
		EducationItems: mapItems(details.GetEducationItems(), func(item *seekerv1.EducationItem) models.EducationItem {
			if item == nil {
				return models.EducationItem{}
			}
			var year *int16
			if item.CompletionYear != nil {
				value := int16(*item.CompletionYear)
				year = &value
			}
			return models.EducationItem{RecordType: item.RecordType, Institution: item.Institution, CompletionYear: year, Specialization: item.Specialization}
		}),
		Skills: mapItems(details.GetSkills(), func(item *seekerv1.Skill) models.NamedItem {
			return models.NamedItem{Name: item.GetName()}
		}),
		Projects: mapItems(details.GetProjects(), func(item *seekerv1.ProjectItem) models.ProjectItem {
			if item == nil {
				return models.ProjectItem{}
			}
			return models.ProjectItem{Title: item.Title, URL: item.Url, Description: item.Description}
		}),
	}
}
