package vacancy

import (
	"fmt"

	vacancyv1 "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/vacancy/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/apperrors"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/pagination"
	dto "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/vacancy"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func toProtoVacancy(v models.Vacancy) *vacancyv1.Vacancy {
	return &vacancyv1.Vacancy{
		Id:         v.ID,
		Version:    int32(v.Version),
		IsFavorite: v.IsFavorite,
		Title:      v.Title,
		ApplyUntil: v.ApplyUntil,
		CreatedAt:  timestamppb.New(v.CreatedAt),
		UpdatedAt:  timestamppb.New(v.UpdatedAt),
		ChangedAt:  timestamppb.New(v.ChangedAt),
		Categories: v.Categories,
		Company: &vacancyv1.Vacancy_Company{
			EmployerId: v.Company.EmployerID,
			Name:       v.Company.Name,
			LogoUrl:    v.Company.LogoURL,
		},
		Content: &vacancyv1.Vacancy_Content{
			Description:      v.Content.Description,
			Responsibilities: v.Content.Responsibilities,
		},
		Requirements: &vacancyv1.Vacancy_Requirements{
			Description:     v.Requirements.Description,
			ExperienceLevel: (*string)(v.Requirements.ExperienceLevel),
		},
		Salary: &vacancyv1.Vacancy_Salary{
			SalaryFrom: v.Salary.SalaryFrom,
			SalaryTo:   v.Salary.SalaryTo,
			Currency:   string(v.Salary.Currency),
		},
		Conditions: &vacancyv1.Vacancy_Conditions{
			Offer:          v.Conditions.Offer,
			EmploymentType: (*string)(v.Conditions.EmploymentType),
			WorkFormat:     (*string)(v.Conditions.WorkFormat),
			WorkSchedule:   (*string)(v.Conditions.WorkSchedule),
			WorkHours:      v.Conditions.WorkHours,
		},
		Location: &vacancyv1.Vacancy_Location{
			City:          v.Location.City,
			OfficeAddress: v.Location.OfficeAddress,
		},
	}
}

func createVacancyInput(employerID int64, req *vacancyv1.CreateVacancyRequest) dto.CreateVacancyInput {
	return dto.CreateVacancyInput{
		EmployerID:       employerID,
		SalaryFrom:       req.SalaryFrom,
		SalaryTo:         req.SalaryTo,
		CategoryIDs:      req.CategoryIds,
		Title:            req.Title,
		Description:      req.Description,
		Responsibilities: req.Responsibilities,
		Requirements:     req.Requirements,
		Currency:         req.Currency,
		Offer:            req.Offer,
		ExperienceLevel:  req.ExperienceLevel,
		EmploymentType:   req.EmploymentType,
		WorkFormat:       req.WorkFormat,
		WorkSchedule:     req.WorkSchedule,
		WorkHours:        req.WorkHours,
		City:             req.City,
		OfficeAddress:    req.OfficeAddress,
	}
}

func updateVacancyInput(employerID int64, req *vacancyv1.UpdateVacancyRequest) (dto.UpdateVacancyInput, error) {
	from, err := salaryUpdate(req.SalaryFrom)
	if err != nil {
		return dto.UpdateVacancyInput{}, err
	}
	to, err := salaryUpdate(req.SalaryTo)
	if err != nil {
		return dto.UpdateVacancyInput{}, err
	}
	var categoryIDs *[]int64
	if req.CategoryIds != nil {
		categoryIDs = &req.CategoryIds.Ids
	}
	return dto.UpdateVacancyInput{
		EmployerID:       employerID,
		VacancyID:        req.VacancyId,
		SalaryFrom:       from,
		SalaryTo:         to,
		CategoryIDs:      categoryIDs,
		Title:            req.Title,
		Description:      req.Description,
		Responsibilities: req.Responsibilities,
		Requirements:     req.Requirements,
		Currency:         req.Currency,
		Offer:            req.Offer,
		ExperienceLevel:  req.ExperienceLevel,
		EmploymentType:   req.EmploymentType,
		WorkFormat:       req.WorkFormat,
		WorkSchedule:     req.WorkSchedule,
		WorkHours:        req.WorkHours,
		City:             req.City,
		OfficeAddress:    req.OfficeAddress,
	}, nil
}

func salaryUpdate(update *vacancyv1.SalaryUpdate) (dto.OptionalSalary, error) {
	if update == nil {
		return dto.OptionalSalary{}, nil
	}
	switch change := update.GetChange().(type) {
	case *vacancyv1.SalaryUpdate_Value:
		if change != nil {
			return dto.OptionalSalary{Provided: true, Value: &change.Value}, nil
		}
	case *vacancyv1.SalaryUpdate_Clear:
		if change != nil && change.Clear == structpb.NullValue_NULL_VALUE {
			return dto.OptionalSalary{Provided: true}, nil
		}
	}
	return dto.OptionalSalary{}, fmt.Errorf("%w: invalid salary update", apperrors.ErrInvalidInput)
}

func toProtoPagination(page pagination.Metadata) *vacancyv1.Pagination {
	return &vacancyv1.Pagination{
		Limit: int32(page.Limit), Total: page.Total, NextCursor: page.NextCursor,
	}
}
