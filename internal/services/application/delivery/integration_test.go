package grpcdelivery

import (
	"context"
	"net"
	"testing"
	"time"

	pb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/application/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/apperrors"
	dto "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/application"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/pagination"
	usecase "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/application/usecase"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/rpcidentity"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/usecase/runtimeconfig"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/proto"
)

func TestApplicationRPCs(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := usecase.NewMockApplicationRepository(ctrl)
	users := usecase.NewMockUserRepository(ctrl)
	resumes := usecase.NewMockResumeRepository(ctrl)
	vacancies := usecase.NewMockVacancyRepository(ctrl)
	server := grpc.NewServer()
	Register(server, usecase.NewApplicationUsecase(repo, resumes, vacancies, users, runtimeconfig.New(nil)))
	listener := bufconn.Listen(1 << 20)
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	conn, err := grpc.NewClient("passthrough:///application", grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return listener.DialContext(ctx) }))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	client := pb.NewApplicationServiceClient(conn)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	seeker := metadata.AppendToOutgoingContext(ctx, rpcidentity.UserIDKey, "10", rpcidentity.RoleKey, "seeker")
	employer := metadata.AppendToOutgoingContext(ctx, rpcidentity.UserIDKey, "20", rpcidentity.RoleKey, "employer")
	duplicate := metadata.AppendToOutgoingContext(seeker, rpcidentity.UserIDKey, "99")
	check := func(err error, code codes.Code) {
		t.Helper()
		if status.Code(err) != code {
			t.Fatalf("error = %v, want %s", err, code)
		}
	}
	create := &pb.CreateApplicationRequest{VacancyId: 7, ResumeId: 8}
	_, err = client.CreateApplication(duplicate, create)
	check(err, codes.Unauthenticated)
	_, err = client.CreateApplication(employer, create)
	check(err, codes.PermissionDenied)
	_, err = client.CreateApplication(seeker, &pb.CreateApplicationRequest{VacancyId: 7})
	check(err, codes.InvalidArgument)
	users.EXPECT().GetRoleByID(gomock.Any(), int64(10)).Return(models.RoleSeeker, nil).Times(3)
	resumes.EXPECT().GetByID(gomock.Any(), 8).Return(models.Resume{SeekerID: 10}, nil)
	resumes.EXPECT().GetByID(gomock.Any(), 9).Return(models.Resume{SeekerID: 10}, nil)
	resumes.EXPECT().GetByID(gomock.Any(), 11).Return(models.Resume{SeekerID: 99}, nil)
	vacancies.EXPECT().GetByID(gomock.Any(), int64(7)).Return(models.Vacancy{ID: 7, Version: 2}, nil).Times(2)
	repo.EXPECT().Create(gomock.Any(), models.Application{SeekerID: 10, ResumeID: 8, VacancyID: 7, VacancyVersion: 2}).
		Return(models.Application{ID: 1, SeekerID: 10, ResumeID: 8, VacancyID: 7, VacancyVersion: 2}, nil)
	repo.EXPECT().Create(gomock.Any(), models.Application{SeekerID: 10, ResumeID: 9, VacancyID: 7, VacancyVersion: 2}).
		Return(models.Application{}, apperrors.ErrConflict)
	created, err := client.CreateApplication(seeker, create)
	check(err, codes.OK)
	if created.GetApplication().GetId() != 1 || created.GetApplication().GetVacancyVersion() != 2 {
		t.Fatalf("create response: %v", created)
	}
	_, err = client.CreateApplication(seeker, &pb.CreateApplicationRequest{VacancyId: 7, ResumeId: 9})
	check(err, codes.AlreadyExists)
	_, err = client.CreateApplication(seeker, &pb.CreateApplicationRequest{VacancyId: 7, ResumeId: 11})
	check(err, codes.PermissionDenied)

	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	other := metadata.AppendToOutgoingContext(ctx, rpcidentity.UserIDKey, "21", rpcidentity.RoleKey, "employer")
	update := &pb.UpdateApplicationStatusRequest{ApplicationId: 1, Status: pb.ApplicationStatusValue_APPLICATION_STATUS_REJECTED}
	_, err = client.UpdateApplicationStatus(seeker, update)
	check(err, codes.PermissionDenied)
	repo.EXPECT().GetVacancyEmployerID(gomock.Any(), int64(1)).Return(int64(20), nil).Times(3)
	_, err = client.UpdateApplicationStatus(other, update)
	check(err, codes.NotFound)
	_, err = client.UpdateApplicationStatus(employer, update)
	check(err, codes.InvalidArgument)
	update.ReasonCode = pb.RejectionReasonCode_REJECTION_REASON_SKILLS_MISMATCH.Enum()
	reason := models.RejectionSkillsMismatch
	repo.EXPECT().UpdateStatus(gomock.Any(), dto.UpdateStatusInput{
		ApplicationID: 1, EmployerID: 20, Status: models.ApplicationRejected, ReasonCode: &reason,
	}).Return(models.ApplicationStatusUpdate{
		ApplicationID: 1, ApplicationStatus: models.ApplicationStatus{Value: models.ApplicationRejected, ReasonCode: &reason, StatusChangedAt: now},
	}, nil)
	updated, err := client.UpdateApplicationStatus(employer, update)
	check(err, codes.OK)
	if updated.GetStatus().GetReasonCode() != *update.ReasonCode {
		t.Fatalf("wrong status response: %v", updated)
	}

	_, err = client.ListSeekerApplications(employer, &pb.ListSeekerApplicationsRequest{})
	check(err, codes.PermissionDenied)
	_, err = client.ListSeekerApplications(seeker, &pb.ListSeekerApplicationsRequest{Cursor: proto.String("")})
	check(err, codes.InvalidArgument)
	repo.EXPECT().ListBySeeker(gomock.Any(), int64(10), pagination.Params{Limit: 2}, dto.SeekerFilters{}).
		Return([]models.SeekerApplication{{ID: 2, CreatedAt: now}, {ID: 1, CreatedAt: now}}, int64(2), nil)
	mine, err := client.ListSeekerApplications(seeker, &pb.ListSeekerApplicationsRequest{Limit: 1})
	check(err, codes.OK)
	if len(mine.GetApplications()) != 1 || mine.GetPagination().GetNextCursor() == "" {
		t.Fatalf("wrong seeker page: %v", mine)
	}

	_, err = client.ListEmployerApplicants(seeker, &pb.ListEmployerApplicantsRequest{Query: "Go"})
	check(err, codes.PermissionDenied)
	_, err = client.ListVacancyApplicants(seeker, &pb.ListVacancyApplicantsRequest{VacancyId: 7, Query: "Go"})
	check(err, codes.PermissionDenied)
	_, err = client.ListVacancyApplicants(employer, &pb.ListVacancyApplicantsRequest{})
	check(err, codes.InvalidArgument)
	repo.EXPECT().ListVacancyApplicants(gomock.Any(), int64(21), int64(7), "Go", pagination.Params{Limit: 13}, dto.ApplicantFilters{}).
		Return(nil, int64(0), apperrors.ErrForbidden)
	_, err = client.ListVacancyApplicants(other, &pb.ListVacancyApplicantsRequest{VacancyId: 7, Query: "Go"})
	check(err, codes.PermissionDenied)
	app := models.Applicant{ApplicationID: 2, CreatedAt: now, Seeker: models.ApplicantSeeker{SeekerID: 10, FirstName: "Anna"}}
	app.Resume = models.ApplicantResume{
		ResumeTitle: "Saved CV",
		Snapshot: &models.ResumeSnapshot{
			CapturedAt:  now,
			Content:     models.ResumeContent{Description: "At submission"},
			Preferences: models.ResumePreferences{TargetPosition: proto.String("Engineer")},
			Career:      models.CareerDetails{Skills: []models.NamedItem{{Name: "Go"}}},
		},
	}
	app.SetAvatarURL("avatars/private/key")
	repo.EXPECT().ListEmployerApplicants(gomock.Any(), int64(20), "Go", pagination.Params{Limit: 2}, dto.ApplicantFilters{}).
		Return([]models.Applicant{app, {ApplicationID: 1, CreatedAt: now}}, int64(2), nil)
	page, err := client.ListEmployerApplicants(employer, &pb.ListEmployerApplicantsRequest{Limit: proto.Int32(1), Query: "Go"})
	check(err, codes.OK)
	if len(page.GetItems()) != 1 || page.GetItems()[0].GetAvatarUrl() != "/api/seekers/10/avatar" ||
		page.GetItems()[0].GetResume().ResumeId != nil || page.GetPagination().GetNextCursor() == "" {
		t.Fatalf("wrong applicant page: %v", page)
	}
	snapshot := page.GetItems()[0].GetResumeSnapshot()
	if !snapshot.GetCapturedAt().AsTime().Equal(now) || snapshot.GetContent().GetDescription() != "At submission" ||
		snapshot.GetPreferences().GetTargetPosition() != "Engineer" || len(snapshot.GetCareer().GetSkills()) != 1 ||
		snapshot.GetCareer().GetSkills()[0].GetName() != "Go" {
		t.Fatalf("wrong submitted resume: %v", snapshot)
	}
	repo.EXPECT().ListVacancyApplicants(gomock.Any(), int64(20), int64(7), "Go",
		pagination.Params{Limit: 2, Cursor: &pagination.Cursor{CreatedAt: now, ID: 2}}, dto.ApplicantFilters{}).
		Return([]models.Applicant{{ApplicationID: 1}}, int64(2), nil)
	page, err = client.ListVacancyApplicants(employer, &pb.ListVacancyApplicantsRequest{
		VacancyId: 7, Limit: proto.Int32(1), Cursor: page.GetPagination().NextCursor, Query: "Go",
	})
	check(err, codes.OK)
	if len(page.GetItems()) != 1 || page.GetItems()[0].GetApplicationId() != 1 || page.GetPagination().NextCursor != nil || page.GetPagination().GetTotal() != 2 {
		t.Fatalf("wrong last page: %v", page)
	}
	repo.EXPECT().ListEmployerApplicants(gomock.Any(), int64(20), "No matches", pagination.Params{Limit: 13}, dto.ApplicantFilters{}).
		Return(nil, int64(0), nil)
	empty, err := client.ListEmployerApplicants(employer, &pb.ListEmployerApplicantsRequest{Query: "No matches"})
	check(err, codes.OK)
	if len(empty.GetItems()) != 0 || empty.GetPagination() == nil || empty.GetPagination().GetTotal() != 0 ||
		empty.GetPagination().NextCursor != nil {
		t.Fatalf("wrong empty search page: %v", empty)
	}
}
