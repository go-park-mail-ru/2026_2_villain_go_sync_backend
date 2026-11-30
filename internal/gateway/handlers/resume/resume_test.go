package resume

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	pb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/seeker/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/security"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/rpcidentity"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

type resumeClient struct {
	pb.ResumeServiceClient
	update func(context.Context, *pb.UpdateResumeRequest) (*pb.UpdateResumeResponse, error)
	list   func(context.Context, *pb.ListResumesRequest) (*pb.ListResumesResponse, error)
}

func (c resumeClient) UpdateResume(ctx context.Context, req *pb.UpdateResumeRequest, _ ...grpc.CallOption) (*pb.UpdateResumeResponse, error) {
	return c.update(ctx, req)
}

func (c resumeClient) ListResumes(ctx context.Context, req *pb.ListResumesRequest, _ ...grpc.CallOption) (*pb.ListResumesResponse, error) {
	return c.list(ctx, req)
}

func TestUpdateResumeHTTP(t *testing.T) {
	for _, tc := range []struct {
		name, fields string
		check        func(*pb.UpdateResumeRequest) bool
	}{
		{"omitted", "", func(r *pb.UpdateResumeRequest) bool {
			return r.GetSalaryChange() == nil && r.GetResume().GetCareer().GetSkills() == nil
		}},
		{"clear", `,"salary_from":null,"skills":[],"city":""`, func(r *pb.UpdateResumeRequest) bool {
			_, clear := r.GetSalaryChange().(*pb.UpdateResumeRequest_ClearSalaryFrom)
			return clear && r.GetResume().GetCareer().GetSkills() != nil && r.GetResume().City != nil
		}},
		{"zero", `,"salary_from":0`, func(r *pb.UpdateResumeRequest) bool {
			value, set := r.GetSalaryChange().(*pb.UpdateResumeRequest_SalaryFrom)
			return set && value.SalaryFrom == 0
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := NewHandler(resumeClient{update: func(ctx context.Context, r *pb.UpdateResumeRequest) (*pb.UpdateResumeResponse, error) {
				md, _ := metadata.FromOutgoingContext(ctx)
				if got := md.Get(rpcidentity.UserIDKey); len(got) != 1 || got[0] != "10" {
					t.Errorf("wrong identity: %v", md)
				}
				if r.GetResumeId() != 7 || !tc.check(r) {
					t.Errorf("wrong request: %v", r)
				}
				return &pb.UpdateResumeResponse{Resume: &pb.Resume{
					Id: 7, SeekerId: 10, Title: "CV", Content: &pb.Resume_Content{Description: "About"},
					Preferences: &pb.Resume_Preferences{TargetPosition: proto.String("Go")},
				}}, nil
			}})
			body := `{"title":"CV","target_position":"Go"` + tc.fields + "}"
			req := httptest.NewRequest(http.MethodPut, "/api/resumes/7", strings.NewReader(body))
			req.SetPathValue("id", "7")
			ctx := security.WithRole(security.WithUserID(req.Context(), 10), models.RoleSeeker)
			rec := httptest.NewRecorder()
			h.Update(rec, req.WithContext(ctx))
			for _, want := range []string{`"title":"CV"`, `"seeker_id":10`, `"description":"About"`, `"salary_from":null`, `"skills":[]`} {
				if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), want) {
					t.Errorf("status=%d, response=%s, want %s", rec.Code, rec.Body, want)
				}
			}
		})
	}
}

func TestListResumesHTTP(t *testing.T) {
	for _, tc := range []struct {
		id   string
		err  error
		code int
	}{{"10", nil, 200}, {"11", status.Error(codes.PermissionDenied, "forbidden"), 403}, {"", nil, 400}} {
		h := NewHandler(resumeClient{list: func(_ context.Context, r *pb.ListResumesRequest) (*pb.ListResumesResponse, error) {
			if tc.id == "" || tc.id == "10" && r.GetSeekerId() != 10 || tc.id == "11" && r.GetSeekerId() != 11 ||
				r.GetQuery() != "Go" || r.GetUpdated() != "week" || r.GetSort() != "oldest" {
				t.Errorf("unexpected list request: %v", r)
			}
			return &pb.ListResumesResponse{}, tc.err
		}})
		req := httptest.NewRequest(http.MethodGet, "/api/resumes?seeker_id="+tc.id+"&query=Go&updated=week&sort=oldest", nil)
		ctx := security.WithRole(security.WithUserID(req.Context(), 10), models.RoleSeeker)
		rec := httptest.NewRecorder()
		h.ListBySeekerID(rec, req.WithContext(ctx))
		if rec.Code != tc.code || tc.code == 200 && rec.Body.String() != "{\"data\":[]}\n" {
			t.Errorf("list status=%d, body=%s", rec.Code, rec.Body)
		}
	}
}
