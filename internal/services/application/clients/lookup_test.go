package clients

import (
	"context"
	"errors"
	"testing"

	seekerpb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/seeker/v1"
	vacancypb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/vacancy/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/apperrors"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/rpcidentity"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type resumeClient struct {
	seekerpb.ResumeServiceClient
	get func(context.Context, *seekerpb.GetResumeRequest) (*seekerpb.GetResumeResponse, error)
}

func (c resumeClient) GetResume(ctx context.Context, r *seekerpb.GetResumeRequest, _ ...grpc.CallOption) (*seekerpb.GetResumeResponse, error) {
	return c.get(ctx, r)
}

type vacancyClient struct {
	vacancypb.VacancyServiceClient
	get func(context.Context, *vacancypb.GetVacancyRequest) (*vacancypb.GetVacancyResponse, error)
}

func (c vacancyClient) GetVacancy(ctx context.Context, r *vacancypb.GetVacancyRequest, _ ...grpc.CallOption) (*vacancypb.GetVacancyResponse, error) {
	return c.get(ctx, r)
}

func TestLookups(t *testing.T) {
	ctx := metadata.NewIncomingContext(t.Context(), metadata.Pairs(rpcidentity.UserIDKey, "10", rpcidentity.RoleKey, "seeker"))
	resumes := Resumes{Client: resumeClient{get: func(ctx context.Context, r *seekerpb.GetResumeRequest) (*seekerpb.GetResumeResponse, error) {
		md, _ := metadata.FromOutgoingContext(ctx)
		id, role := md.Get(rpcidentity.UserIDKey), md.Get(rpcidentity.RoleKey)
		if len(id) != 1 || id[0] != "10" || len(role) != 1 || role[0] != "seeker" {
			t.Errorf("unexpected forwarded identity: %v", md)
		}
		if _, ok := ctx.Deadline(); !ok {
			t.Error("missing deadline")
		}
		if r.GetResumeId() == 9 {
			return nil, status.Error(codes.PermissionDenied, "forbidden")
		}
		return &seekerpb.GetResumeResponse{Resume: &seekerpb.Resume{Id: r.GetResumeId(), SeekerId: 10}}, nil
	}}}
	if r, err := resumes.GetByID(ctx, 8); err != nil || r.ID != 8 || r.SeekerID != 10 {
		t.Fatalf("resume = %v, %v", r, err)
	}
	if _, err := resumes.GetByID(ctx, 9); !errors.Is(err, apperrors.ErrForbidden) {
		t.Fatalf("error = %v, want forbidden", err)
	}
	if _, err := resumes.GetByID(t.Context(), 8); !errors.Is(err, apperrors.ErrForbidden) {
		t.Fatalf("error = %v, want forbidden for missing metadata", err)
	}

	vacancies := Vacancies{Client: vacancyClient{get: func(_ context.Context, r *vacancypb.GetVacancyRequest) (*vacancypb.GetVacancyResponse, error) {
		if r.GetId() == 0 {
			return nil, status.Error(codes.NotFound, "missing")
		}
		return &vacancypb.GetVacancyResponse{Vacancy: &vacancypb.Vacancy{Id: r.GetId(), Version: 2}}, nil
	}}}
	if v, err := vacancies.GetByID(ctx, 7); err != nil || v.ID != 7 || v.Version != 2 {
		t.Fatalf("vacancy = %v, %v", v, err)
	}
	if _, err := vacancies.GetByID(ctx, 0); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("error = %v, want not found", err)
	}
}
