package vacancy_test

import (
	"context"
	"slices"
	"testing"

	pb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/vacancy/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/rpcidentity"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/types/known/emptypb"
)

type fakeVacancyClient struct {
	pb.VacancyServiceClient
	get          func(context.Context, *pb.GetVacancyRequest) (*pb.GetVacancyResponse, error)
	list         func(context.Context, *pb.ListVacanciesRequest) (*pb.ListVacanciesResponse, error)
	listEmployer func(context.Context, *pb.ListEmployerVacanciesRequest) (*pb.ListEmployerVacanciesResponse, error)
	create       func(context.Context, *pb.CreateVacancyRequest) (*pb.CreateVacancyResponse, error)
	update       func(context.Context, *pb.UpdateVacancyRequest) (*pb.UpdateVacancyResponse, error)
	delete       func(context.Context, *pb.DeleteVacancyRequest) (*emptypb.Empty, error)
}

func (c *fakeVacancyClient) GetVacancy(ctx context.Context, req *pb.GetVacancyRequest, _ ...grpc.CallOption) (*pb.GetVacancyResponse, error) {
	return c.get(ctx, req)
}

func (c *fakeVacancyClient) ListVacancies(ctx context.Context, req *pb.ListVacanciesRequest, _ ...grpc.CallOption) (*pb.ListVacanciesResponse, error) {
	return c.list(ctx, req)
}

func (c *fakeVacancyClient) ListEmployerVacancies(ctx context.Context, req *pb.ListEmployerVacanciesRequest, _ ...grpc.CallOption) (*pb.ListEmployerVacanciesResponse, error) {
	return c.listEmployer(ctx, req)
}

func (c *fakeVacancyClient) CreateVacancy(ctx context.Context, req *pb.CreateVacancyRequest, _ ...grpc.CallOption) (*pb.CreateVacancyResponse, error) {
	return c.create(ctx, req)
}

func (c *fakeVacancyClient) UpdateVacancy(ctx context.Context, req *pb.UpdateVacancyRequest, _ ...grpc.CallOption) (*pb.UpdateVacancyResponse, error) {
	return c.update(ctx, req)
}

func (c *fakeVacancyClient) DeleteVacancy(ctx context.Context, req *pb.DeleteVacancyRequest, _ ...grpc.CallOption) (*emptypb.Empty, error) {
	return c.delete(ctx, req)
}

func checkEmployerMetadata(t *testing.T, ctx context.Context) {
	t.Helper()
	md, _ := metadata.FromOutgoingContext(ctx)
	if !slices.Equal(md.Get(rpcidentity.UserIDKey), []string{"12"}) || !slices.Equal(md.Get(rpcidentity.RoleKey), []string{"employer"}) {
		t.Errorf("unexpected identity metadata: %v", md)
	}
}
