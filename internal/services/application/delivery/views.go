package grpcdelivery

import (
	"context"
	"time"

	pb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/application/v1"
	usecase "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/application/usecase"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

type ViewServer struct {
	pb.UnimplementedApplicationViewServiceServer
	Views *usecase.Views
}

func (s *ViewServer) GetIndicators(ctx context.Context, _ *emptypb.Empty) (*pb.ApplicationIndicators, error) {
	user, role, err := identityFromContext(ctx)
	if err != nil {
		return nil, err
	}
	counters, err := s.Views.Indicators(ctx, user, role)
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
	if err := s.Views.MarkApplicationSeen(ctx, user, role, req.GetApplicationId(), through); err != nil {
		return nil, toGRPCError(err)
	}
	return &emptypb.Empty{}, nil
}
