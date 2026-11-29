package seeker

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
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/proto"
)

type seekerClient struct {
	pb.SeekerServiceClient
	update func(context.Context, *pb.UpdateSeekerProfileRequest) (*pb.UpdateSeekerProfileResponse, error)
}

func (c seekerClient) UpdateSeekerProfile(ctx context.Context, req *pb.UpdateSeekerProfileRequest, _ ...grpc.CallOption) (*pb.UpdateSeekerProfileResponse, error) {
	return c.update(ctx, req)
}

func TestUpdateSeekerHTTP(t *testing.T) {
	h := NewHandler(seekerClient{update: func(ctx context.Context, req *pb.UpdateSeekerProfileRequest) (*pb.UpdateSeekerProfileResponse, error) {
		md, _ := metadata.FromOutgoingContext(ctx)
		if got := md.Get(rpcidentity.UserIDKey); len(got) != 1 || got[0] != "42" {
			t.Errorf("wrong identity: %v", md)
		}
		if req.GetFirstName() != "Anna" || req.GetCareer().GetSkills() == nil || req.GetCareer().GetProjects() != nil {
			t.Errorf("wrong profile request: %v", req)
		}
		return &pb.UpdateSeekerProfileResponse{Profile: &pb.SeekerProfile{
			Profile: &pb.SeekerProfile_Profile{UserId: 42},
			PersonalInfo: &pb.SeekerProfile_PersonalInfo{
				FirstName: "Anna", AvatarUrl: proto.String("/api/seekers/42/avatar"),
			},
		}}, nil
	}})
	req := httptest.NewRequest(http.MethodPut, "/api/profile/seeker", strings.NewReader(`{"first_name":"Anna","last_name":"Example","skills":[]}`))
	ctx := security.WithRole(security.WithUserID(req.Context(), 42), models.RoleSeeker)
	rec := httptest.NewRecorder()
	h.UpdateSeeker(rec, req.WithContext(ctx))
	for _, want := range []string{`"user_id":42`, `"first_name":"Anna"`, `"avatar_url":"/api/seekers/42/avatar"`, `"skills":[]`} {
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), want) {
			t.Errorf("status=%d, response=%s, want %s", rec.Code, rec.Body, want)
		}
	}
}
