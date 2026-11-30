package application

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	pb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/application/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/security"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/rpcidentity"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

type fakeClient struct {
	pb.ApplicationServiceClient
	t *testing.T
}

func (f fakeClient) check(ctx context.Context, role string) {
	f.t.Helper()
	md, _ := metadata.FromOutgoingContext(ctx)
	if ids, roles := md.Get(rpcidentity.UserIDKey), md.Get(rpcidentity.RoleKey); len(ids) != 1 || ids[0] != "10" || len(roles) != 1 || roles[0] != role {
		f.t.Errorf("wrong identity: %v", md)
	}
}

func (f fakeClient) CreateApplication(ctx context.Context, req *pb.CreateApplicationRequest, _ ...grpc.CallOption) (*pb.CreateApplicationResponse, error) {
	f.check(ctx, "seeker")
	if req.GetVacancyId() != 7 {
		f.t.Errorf("unexpected create request: %v", req)
	}
	if req.GetResumeId() == 9 {
		return nil, status.Error(codes.AlreadyExists, "conflict")
	}
	return &pb.CreateApplicationResponse{Application: &pb.Application{Id: 1, SeekerId: 10, VacancyId: 7, ResumeId: req.GetResumeId()}}, nil
}

const rejectionExplanation = "Для роли нужен опыт разработки на Go"

func (f fakeClient) UpdateApplicationStatus(ctx context.Context, req *pb.UpdateApplicationStatusRequest, _ ...grpc.CallOption) (*pb.UpdateApplicationStatusResponse, error) {
	f.check(ctx, "employer")
	if req.GetStatus() != pb.ApplicationStatusValue_APPLICATION_STATUS_REJECTED || req.GetReasonCode() != pb.RejectionReasonCode_REJECTION_REASON_SKILLS_MISMATCH ||
		req.GetComment() != rejectionExplanation {
		f.t.Errorf("unexpected update request: %v", req)
	}
	return &pb.UpdateApplicationStatusResponse{ApplicationId: req.GetApplicationId(), Status: &pb.ApplicationStatus{
		Value: req.GetStatus(), ReasonCode: req.ReasonCode, StatusComment: req.Comment,
	}}, nil
}

func (f fakeClient) ListSeekerApplications(ctx context.Context, req *pb.ListSeekerApplicationsRequest, _ ...grpc.CallOption) (*pb.ListSeekerApplicationsResponse, error) {
	f.check(ctx, "seeker")
	if req.GetLimit() != 12 || req.GetQuery() != "Studio" || req.GetStatusGroup() != "completed" || req.GetSort() != "oldest" {
		f.t.Errorf("wrong seeker applications request: %v", req)
	}
	rejected := &pb.ApplicationStatus{
		Value:         pb.ApplicationStatusValue_APPLICATION_STATUS_REJECTED,
		ReasonCode:    pb.RejectionReasonCode_REJECTION_REASON_SKILLS_MISMATCH.Enum(),
		StatusComment: proto.String(rejectionExplanation),
	}
	return &pb.ListSeekerApplicationsResponse{
		Applications: []*pb.SeekerApplication{{
			Id: 1, Status: rejected, StatusHistory: []*pb.ApplicationStatus{
				{Value: pb.ApplicationStatusValue_APPLICATION_STATUS_CREATED}, rejected,
			},
		}},
		Pagination: &pb.Pagination{Limit: 12, Total: 1},
	}, nil
}

func (f fakeClient) ListEmployerApplicants(ctx context.Context, req *pb.ListEmployerApplicantsRequest, _ ...grpc.CallOption) (*pb.ListApplicantsResponse, error) {
	f.check(ctx, "employer")
	if req.GetLimit() != 12 || req.GetQuery() != "Anna Example" || req.GetVacancyId() != 7 || req.GetAppliedFrom() != "2026-11-01" || req.GetAppliedTo() != "2026-11-30" {
		f.t.Errorf("wrong employer applicants request: %v", req)
	}
	return applicantFixture(12), nil
}

func (f fakeClient) ListVacancyApplicants(ctx context.Context, req *pb.ListVacancyApplicantsRequest, _ ...grpc.CallOption) (*pb.ListApplicantsResponse, error) {
	f.check(ctx, "employer")
	if req.GetVacancyId() != 7 || req.GetLimit() != 2 || req.GetQuery() != "Go" || req.GetAppliedTo() != "2026-11-30" {
		f.t.Errorf("wrong vacancy request: %v", req)
	}
	return applicantFixture(2), nil
}

func applicantFixture(limit int32) *pb.ListApplicantsResponse {
	return &pb.ListApplicantsResponse{
		Items: []*pb.Applicant{{
			ApplicationId: 1, SeekerId: 10, FirstName: "Anna", AvatarUrl: proto.String("/api/seekers/10/avatar"),
			Vacancy:       &pb.ApplicationVacancyInfo{VacancyId: 7, VacancyTitle: "Go"},
			Resume:        &pb.ApplicationResumeInfo{ResumeTitle: "Snapshot"},
			Status:        &pb.ApplicationStatus{Value: pb.ApplicationStatusValue_APPLICATION_STATUS_CREATED},
			StatusHistory: []*pb.ApplicationStatus{{Value: pb.ApplicationStatusValue_APPLICATION_STATUS_CREATED}},
		}},
		Pagination: &pb.Pagination{Limit: limit, Total: 1},
	}
}

func TestApplicationHTTPContract(t *testing.T) {
	h := NewHandler(fakeClient{t: t})
	for _, tc := range []struct {
		name, method, url, id, body string
		role                        models.Role
		handler                     http.HandlerFunc
		code                        int
		contains                    []string
	}{
		{"create", "POST", "/api/vacancies/7/applications", "7", `{"resume_id":8}`, models.RoleSeeker, h.Create, 201, []string{`"id":1`, `"cover_letter":null`}},
		{"duplicate", "POST", "/api/vacancies/7/applications", "7", `{"resume_id":9}`, models.RoleSeeker, h.Create, 409, []string{`"error":`}},
		{"rejection", "PATCH", "/api/employer/applications/1/status", "1", `{"status":"rejected","reason_code":"skills_mismatch","comment":"` + rejectionExplanation + `"}`, models.RoleEmployer, h.UpdateStatus, 200,
			[]string{`"status":"rejected"`, `"reason_code":"skills_mismatch"`, `"status_comment":"` + rejectionExplanation + `"`}},
		{"removed status", "PATCH", "/api/employer/applications/1/status", "1", `{"status":"accepted"}`, models.RoleEmployer, h.UpdateStatus, 400, []string{`"error":`}},
		{"mine", "GET", "/api/seeker/applications?query=Studio&status_group=completed&sort=oldest", "", "", models.RoleSeeker, h.ListMine, 200, []string{`"status_history":[{"status":"created"`, `"status_comment":"` + rejectionExplanation + `"`, `"next_cursor":null`}},
		{"empty cursor", "GET", "/api/seeker/applications?cursor=", "", "", models.RoleSeeker, h.ListMine, 400, []string{`"error":`}},
		{"all applicants", "GET", "/api/employer/applications?query=Anna+Example&vacancy_id=7&applied_from=2026-11-01&applied_to=2026-11-30", "", "", models.RoleEmployer, h.ListEmployerApplicants, 200,
			[]string{`"application_id":1`, `"first_name":"Anna"`, `"avatar_url":"/api/seekers/10/avatar"`, `"resume_id":null`, `"resume_title":"Snapshot"`, `"status_history":[{"status":"created"`}},
		{"vacancy applicants", "GET", "/api/vacancies/7/applicants?limit=2&query=Go&applied_to=2026-11-30", "7", "", models.RoleEmployer, h.ListVacancyApplicants, 200,
			[]string{`"limit":2`, `"status":"created"`, `"status_changed_at":null`}},
		{"missing identity", "GET", "/api/employer/applications", "", "", "", h.ListEmployerApplicants, 401, []string{`"error":"unauthorized"`}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.url, strings.NewReader(tc.body))
			req.SetPathValue("id", tc.id)
			if tc.role != "" {
				req = req.WithContext(security.WithRole(security.WithUserID(req.Context(), 10), tc.role))
			}
			rec := httptest.NewRecorder()
			tc.handler(rec, req)
			if rec.Code != tc.code {
				t.Fatalf("status=%d, want %d: %s", rec.Code, tc.code, rec.Body)
			}
			for _, value := range tc.contains {
				if !strings.Contains(rec.Body.String(), value) {
					t.Errorf("missing %s in %s", value, rec.Body)
				}
			}
		})
	}
}
