package company

import (
	"time"

	pb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/vacancy/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/profile"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/structured"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/sanitizer"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func updateProfileRequest(req profile.UpdateEmployerRequest, details models.CompanyDetails) *pb.UpdateCompanyProfileRequest {
	result := &pb.UpdateCompanyProfileRequest{
		CompanyName: req.CompanyName.String(), Description: req.Description.String(), Website: req.Website.String(),
		Industry: sanitizer.Ptr(req.Industry), TeamSize: sanitizer.Ptr(req.TeamSize), Benefits: sanitizer.Ptr(req.Benefits),
		MainCity: sanitizer.Ptr(req.MainCity), OfficeAddress: sanitizer.Ptr(req.OfficeAddress), HiringEmail: sanitizer.Ptr(req.HiringEmail),
	}
	for _, tech := range details.Technologies {
		result.Technologies = append(result.Technologies, &pb.Technology{Name: tech.Name})
	}
	for _, item := range details.Culture {
		result.Culture = append(result.Culture, &pb.CultureItem{
			Title: item.Title, ShortDescription: item.ShortDescription, Description: item.Description,
		})
	}
	return result
}

func employerResponse(p *pb.CompanyProfile) profile.EmployerResponse {
	info, company, contacts, loc := p.GetProfile(), p.GetCompany(), p.GetContacts(), p.GetLocation()
	result := profile.EmployerResponse{
		ProfileResponse: profile.ProfileResponse{
			UserID: int(info.GetUserId()), Description: info.GetDescription(),
			CreatedAt: timestamp(info.GetCreatedAt()), UpdatedAt: timestamp(info.GetUpdatedAt()),
		},
		CompanyName: company.GetCompanyName(), Website: contacts.GetWebsite(),
		CompanyDetailsResponse: structured.CompanyDetailsResponse{
			Technologies: make([]structured.NamedItemResponse, 0, len(p.GetDetails().GetTechnologies())),
			Culture:      make([]structured.CultureItemResponse, 0, len(p.GetDetails().GetCulture())),
		},
	}
	if company != nil {
		result.Industry, result.TeamSize, result.Benefits, result.LogoURL = company.Industry, company.TeamSize, company.Benefits, company.LogoUrl
	}
	if contacts != nil {
		result.HiringEmail = contacts.HiringEmail
	}
	if loc != nil {
		result.MainCity, result.OfficeAddress = loc.MainCity, loc.OfficeAddress
	}
	for _, tech := range p.GetDetails().GetTechnologies() {
		result.Technologies = append(result.Technologies, structured.NamedItemResponse{Name: tech.GetName()})
	}
	for _, item := range p.GetDetails().GetCulture() {
		if item != nil {
			result.Culture = append(result.Culture, structured.CultureItemResponse{
				Title: item.Title, ShortDescription: item.ShortDescription, Description: item.Description,
			})
		}
	}
	return result
}

func timestamp(ts *timestamppb.Timestamp) time.Time {
	if ts == nil {
		return time.Time{}
	}
	return ts.AsTime()
}
