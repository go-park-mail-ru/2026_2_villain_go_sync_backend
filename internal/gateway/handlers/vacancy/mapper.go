package vacancy

import (
	"time"

	pb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/vacancy/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/pagination"
	dto "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/vacancy"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func newVacancyHTTPResponse(v *pb.Vacancy) dto.VacancyResponse {
	company, content, requirements := v.GetCompany(), v.GetContent(), v.GetRequirements()
	salary, conditions, location := v.GetSalary(), v.GetConditions(), v.GetLocation()

	response := dto.VacancyResponse{
		ID: v.GetId(), Version: int(v.GetVersion()), Title: v.GetTitle(),
		CreatedAt: timestamp(v.GetCreatedAt()), UpdatedAt: timestamp(v.GetUpdatedAt()), ChangedAt: timestamp(v.GetChangedAt()),
		EmployerID: company.GetEmployerId(), CompanyName: company.GetName(),
		Description: content.GetDescription(), Responsibilities: content.GetResponsibilities(), Requirements: requirements.GetDescription(),
		Currency: salary.GetCurrency(), Categories: append([]string{}, v.GetCategories()...),
	}
	if v != nil {
		response.ApplyUntil = v.ApplyUntil
	}
	if company != nil {
		response.LogoURL = company.LogoUrl
	}
	if requirements != nil {
		response.ExperienceLevel = requirements.ExperienceLevel
	}
	if salary != nil {
		response.SalaryFrom, response.SalaryTo = salary.SalaryFrom, salary.SalaryTo
	}
	if conditions != nil {
		response.Offer, response.EmploymentType, response.WorkFormat = conditions.Offer, conditions.EmploymentType, conditions.WorkFormat
		response.WorkSchedule, response.WorkHours = conditions.WorkSchedule, conditions.WorkHours
	}
	if location != nil {
		response.City, response.OfficeAddress = location.City, location.OfficeAddress
	}
	return response
}

func newVacancyWithFavorite(v *pb.Vacancy) dto.VacancyWithFavoriteResponse {
	return dto.VacancyWithFavoriteResponse{
		VacancyResponse: newVacancyHTTPResponse(v),
		IsFavorite:      v.GetIsFavorite(),
	}
}

func newCatalogPageHTTPResponse(items []*pb.Vacancy, page *pb.Pagination) pagination.Response[dto.VacancyWithFavoriteResponse] {
	result := make([]dto.VacancyWithFavoriteResponse, len(items))
	for i, item := range items {
		result[i] = newVacancyWithFavorite(item)
	}
	return pagination.Response[dto.VacancyWithFavoriteResponse]{Items: result, Pagination: paginationMetadata(page)}
}

func newVacancyPageHTTPResponse(items []*pb.Vacancy, page *pb.Pagination) pagination.Response[dto.VacancyResponse] {
	result := pagination.Response[dto.VacancyResponse]{
		Items: make([]dto.VacancyResponse, 0, len(items)),
	}
	for _, item := range items {
		result.Items = append(result.Items, newVacancyHTTPResponse(item))
	}
	if page != nil {
		result.Pagination = paginationMetadata(page)
	}
	return result
}

func paginationMetadata(page *pb.Pagination) pagination.Metadata {
	return pagination.Metadata{Limit: int(page.GetLimit()), Total: page.GetTotal(), NextCursor: page.NextCursor}
}

func timestamp(ts *timestamppb.Timestamp) time.Time {
	if ts == nil {
		return time.Time{}
	}
	return ts.AsTime()
}
