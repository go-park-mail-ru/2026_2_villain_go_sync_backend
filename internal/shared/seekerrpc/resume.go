package seekerrpc

import (
	"time"

	pb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/seeker/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func ResumeToProto(r models.Resume) *pb.Resume {
	p := r.Preferences
	return &pb.Resume{
		Id: int64(r.ID), SeekerId: int64(r.SeekerID), Title: r.Title,
		CreatedAt: timestamppb.New(r.CreatedAt), UpdatedAt: timestamppb.New(r.UpdatedAt),
		Content: resumeContentToProto(r.Content),
		Preferences: &pb.Resume_Preferences{
			TargetPosition: p.TargetPosition, City: p.City, EmploymentType: (*string)(p.EmploymentType),
			WorkFormat: (*string)(p.WorkFormat), WorkSchedule: (*string)(p.WorkSchedule), SalaryFrom: p.SalaryFrom,
		},
		Career: CareerToProto(r.Career),
	}
}

func ResumeFromProto(r *pb.Resume) models.Resume {
	p := r.GetPreferences()
	if p == nil {
		p = &pb.Resume_Preferences{}
	}
	return models.Resume{
		ID: int(r.GetId()), SeekerID: int(r.GetSeekerId()), Title: r.GetTitle(),
		CreatedAt: Timestamp(r.GetCreatedAt()), UpdatedAt: Timestamp(r.GetUpdatedAt()),
		Content: ResumeContentFromProto(r.GetContent()),
		Preferences: models.ResumePreferences{
			TargetPosition: p.TargetPosition, City: p.City, EmploymentType: (*models.EmploymentType)(p.EmploymentType),
			WorkFormat: (*models.WorkFormat)(p.WorkFormat), WorkSchedule: (*models.WorkSchedule)(p.WorkSchedule), SalaryFrom: p.SalaryFrom,
		},
		Career: CareerResponseFromProto(r.GetCareer()),
	}
}

func ResumeInputToProto(r models.Resume) *pb.ResumeInput {
	p := r.Preferences
	result := &pb.ResumeInput{
		Title: r.Title, Content: resumeContentToProto(r.Content), City: p.City,
		EmploymentType: (*string)(p.EmploymentType), WorkFormat: (*string)(p.WorkFormat),
		WorkSchedule: (*string)(p.WorkSchedule), Career: CareerInputToProto(r.Career),
	}
	if p.TargetPosition != nil {
		result.TargetPosition = *p.TargetPosition
	}
	return result
}

func ResumeContentFromProto(content *pb.Resume_Content) models.ResumeContent {
	if content == nil {
		return models.ResumeContent{}
	}
	return models.ResumeContent{
		Description: content.Description, Experience: content.Experience, Education: content.Education,
		PortfolioURL: content.PortfolioUrl, Languages: content.Languages,
	}
}

func resumeContentToProto(content models.ResumeContent) *pb.Resume_Content {
	return &pb.Resume_Content{
		Description: content.Description, Experience: content.Experience, Education: content.Education,
		PortfolioUrl: content.PortfolioURL, Languages: content.Languages,
	}
}

func Timestamp(ts *timestamppb.Timestamp) time.Time {
	if ts == nil {
		return time.Time{}
	}
	return ts.AsTime()
}
