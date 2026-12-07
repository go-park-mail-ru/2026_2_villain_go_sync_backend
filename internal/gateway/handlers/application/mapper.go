package application

import (
	"strings"
	"time"

	pb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/application/v1"
	dto "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/application"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/pagination"
	resumedto "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/resume"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/seekerrpc"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func applicationResponse(a *pb.Application) dto.ApplicationResponse {
	return dto.ApplicationResponse{
		ID: a.GetId(), SeekerID: a.GetSeekerId(), VacancyID: a.GetVacancyId(), VacancyVersion: int(a.GetVacancyVersion()),
		ResumeID: a.GetResumeId(), CoverLetter: a.CoverLetter, CreatedAt: timestamp(a.GetCreatedAt()), UpdatedAt: timestamp(a.GetUpdatedAt()),
	}
}

func statusResponse(s *pb.ApplicationStatus) dto.ApplicationStatusResponse {
	response := dto.ApplicationStatusResponse{
		Status: statusName(s.GetValue()), StatusChangedAt: timestamp(s.GetStatusChangedAt()),
	}
	if s != nil {
		response.ReasonCode, response.StatusComment = reasonName(s.ReasonCode), s.StatusComment
	}
	return response
}

func seekerApplicationResponse(a *pb.SeekerApplication) dto.SeekerApplicationResponse {
	vacancy, resume := a.GetVacancy(), a.GetResume()
	response := dto.SeekerApplicationResponse{
		ID: a.GetId(), SeekerID: a.GetSeekerId(), CreatedAt: timestamp(a.GetCreatedAt()), UpdatedAt: timestamp(a.GetUpdatedAt()),
		VacancyID: vacancy.GetVacancyId(), VacancyVersion: int(vacancy.GetVacancyVersion()),
		VacancyTitle: vacancy.GetVacancyTitle(), CompanyName: vacancy.GetCompanyName(),
		StatusHistory: statusHistoryResponse(a.GetStatusHistory()),
		ResumeTitle:   resume.GetResumeTitle(), ApplicationStatusResponse: statusResponse(a.GetStatus()),
	}
	if a != nil {
		response.CoverLetter = a.CoverLetter
	}
	if resume != nil {
		response.ResumeID = resume.ResumeId
	}
	return response
}

func applicantResponse(a *pb.Applicant) dto.ApplicantResponse {
	vacancy, resume, status := a.GetVacancy(), a.GetResume(), a.GetStatus()
	response := dto.ApplicantResponse{
		ApplicationID: a.GetApplicationId(), AppliedAt: timestamp(a.GetAppliedAt()),
		CreatedAt: timestamp(a.GetCreatedAt()), UpdatedAt: timestamp(a.GetUpdatedAt()),
		SeekerID: a.GetSeekerId(), FirstName: a.GetFirstName(), LastName: a.GetLastName(),
		VacancyID: vacancy.GetVacancyId(), VacancyVersion: int(vacancy.GetVacancyVersion()), VacancyTitle: vacancy.GetVacancyTitle(),
		StatusHistory: statusHistoryResponse(a.GetStatusHistory()),
		ResumeTitle:   resume.GetResumeTitle(), Status: statusName(status.GetValue()),
	}
	if a != nil {
		response.CoverLetter, response.AvatarURL = a.CoverLetter, a.AvatarUrl
		response.StatusHistoryID, response.StatusChangedBy = a.StatusHistoryId, a.StatusChangedBy
	}
	if resume != nil {
		response.ResumeID = resume.ResumeId
	}
	if snapshot := a.GetResumeSnapshot(); snapshot != nil {
		response.ResumeSnapshot = &dto.ResumeSnapshotResponse{
			CapturedAt: timestamp(snapshot.GetCapturedAt()),
			ResumeDetailsResponse: resumedto.NewResumeDetailsResponse(resume.GetResumeTitle(),
				seekerrpc.ResumeContentFromProto(snapshot.GetContent()),
				seekerrpc.ResumePreferencesFromProto(snapshot.GetPreferences()),
				seekerrpc.CareerResponseFromProto(snapshot.GetCareer())),
		}
	}
	if status != nil {
		response.ReasonCode, response.StatusComment = reasonName(status.ReasonCode), status.StatusComment
		if status.StatusChangedAt != nil {
			changedAt := timestamp(status.StatusChangedAt)
			response.StatusChangedAt = &changedAt
		}
	}
	return response
}

func statusHistoryResponse(events []*pb.ApplicationStatus) []dto.ApplicationStatusResponse {
	history := make([]dto.ApplicationStatusResponse, len(events))
	for i, event := range events {
		history[i] = statusResponse(event)
	}
	return history
}

func statusName(value pb.ApplicationStatusValue) string {
	if value == pb.ApplicationStatusValue_APPLICATION_STATUS_UNSPECIFIED {
		return ""
	}
	return strings.ToLower(strings.TrimPrefix(value.String(), "APPLICATION_STATUS_"))
}

func reasonName(value *pb.RejectionReasonCode) *string {
	if value == nil || *value == pb.RejectionReasonCode_REJECTION_REASON_UNSPECIFIED {
		return nil
	}
	name := strings.ToLower(strings.TrimPrefix(value.String(), "REJECTION_REASON_"))
	return &name
}

func paginationResponse(page *pb.Pagination) pagination.Metadata {
	return pagination.Metadata{Limit: int(page.GetLimit()), Total: page.GetTotal(), NextCursor: page.NextCursor}
}

func timestamp(ts *timestamppb.Timestamp) time.Time {
	if ts == nil {
		return time.Time{}
	}
	return ts.AsTime()
}
