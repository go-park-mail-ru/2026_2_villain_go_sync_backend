package grpcdelivery

import (
	"context"
	"time"

	pb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/application/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

type ViewUsecase interface {
	Indicators(context.Context, int64, models.Role) (models.ApplicationIndicators, error)
	MarkApplicationSeen(context.Context, int64, models.Role, int64, *time.Time) error
}

type ViewServer struct {
	pb.UnimplementedApplicationViewServiceServer
	views ViewUsecase
}

func NewViewServer(views ViewUsecase) *ViewServer {
	return &ViewServer{views: views}
}

func (s *ViewServer) GetIndicators(ctx context.Context, _ *emptypb.Empty) (*pb.ApplicationIndicators, error) {
	user, role, err := identityFromContext(ctx)
	if err != nil {
		return nil, err
	}
	counters, err := s.views.Indicators(ctx, user, role)
	if err != nil {
		return nil, toGRPCError(err)
	}
	return &pb.ApplicationIndicators{
		UnseenApplicationUpdatesCount: counters.UnseenApplicationUpdatesCount, NewApplicationsCount: counters.NewApplicationsCount}, nil
}

func (s *ViewServer) MarkApplicationSeen(ctx context.Context, req *pb.MarkApplicationSeenRequest) (*emptypb.Empty, error) {
	user, role, err := identityFromContext(ctx)
	if err != nil {
		return nil, err
	}
	var through *time.Time
	if ts := req.GetThrough(); ts != nil {
		if !ts.IsValid() {
			return nil, status.Error(codes.InvalidArgument, "invalid timestamp")
		}
		value := ts.AsTime()
		through = &value
	}
	if err := s.views.MarkApplicationSeen(ctx, user, role, req.GetApplicationId(), through); err != nil {
		return nil, toGRPCError(err)
	}
	return &emptypb.Empty{}, nil
}
