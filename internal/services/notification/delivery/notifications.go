package grpcdelivery

import (
	"context"
	"errors"
	"time"

	pb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/notification/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/apperrors"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/pagination"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/rpcerrors"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/rpcidentity"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type NotificationUsecase interface {
	List(context.Context, int64, pagination.Params) (pagination.Response[models.Notification], int64, error)
	UnreadCount(context.Context, int64) (int64, error)
	MarkRead(context.Context, int64, int64) error
	MarkAllRead(context.Context, int64, *int64) (time.Time, error)
	Dismiss(context.Context, int64, int64) error
	Publish(context.Context, models.ApplicationEvent) error
	Watch(context.Context, int64, func(models.NotificationEvent) error) error
}

type NotificationServer struct {
	pb.UnimplementedNotificationServiceServer
	notifications NotificationUsecase
}

func NewNotificationServer(uc NotificationUsecase) *NotificationServer {
	return &NotificationServer{notifications: uc}
}

func notificationProto(item *models.Notification) *pb.Notification {
	if item == nil {
		return nil
	}
	msg := &pb.Notification{Id: item.ID, UserId: item.UserID, Type: item.Type, Title: item.Title, Text: item.Text,
		CreatedAt: timestamppb.New(item.CreatedAt), ApplicationId: item.ApplicationID, VacancyId: item.VacancyID}
	if item.ReadAt != nil {
		msg.ReadAt = timestamppb.New(*item.ReadAt)
	}
	return msg
}

func (s *NotificationServer) ListNotifications(ctx context.Context, req *pb.ListNotificationsRequest) (*pb.ListNotificationsResponse, error) {
	user, err := identityFromContext(ctx)
	if err != nil {
		return nil, err
	}
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}
	var limit *int
	if req.Limit != nil {
		limit = new(int(req.GetLimit()))
	}
	params, err := pagination.NewParams(limit, req.Cursor)
	if err == nil {
		err = params.SetSort("")
	}
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	page, through, err := s.notifications.List(ctx, user, params)
	if err != nil {
		return nil, toGRPCError(err)
	}
	response := &pb.ListNotificationsResponse{
		ReadThrough: through,
		Pagination:  &pb.Pagination{Limit: int32(page.Pagination.Limit), Total: page.Pagination.Total, NextCursor: page.Pagination.NextCursor},
	}
	for i := range page.Items {
		response.Items = append(response.Items, notificationProto(&page.Items[i]))
	}
	return response, nil
}

func (s *NotificationServer) UnreadCount(ctx context.Context, _ *emptypb.Empty) (*pb.UnreadCountResponse, error) {
	user, err := identityFromContext(ctx)
	if err != nil {
		return nil, err
	}
	count, err := s.notifications.UnreadCount(ctx, user)
	if err != nil {
		return nil, toGRPCError(err)
	}
	return &pb.UnreadCountResponse{UnreadCount: count}, nil
}

func notificationResult(err error) (*emptypb.Empty, error) {
	if err != nil {
		return nil, toGRPCError(err)
	}
	return &emptypb.Empty{}, nil
}

func (s *NotificationServer) MarkRead(ctx context.Context, req *pb.MarkReadRequest) (*emptypb.Empty, error) {
	user, err := identityFromContext(ctx)
	if err != nil {
		return nil, err
	}
	return notificationResult(s.notifications.MarkRead(ctx, user, req.GetNotificationId()))
}

func (s *NotificationServer) Dismiss(ctx context.Context, req *pb.MarkReadRequest) (*emptypb.Empty, error) {
	user, err := identityFromContext(ctx)
	if err != nil {
		return nil, err
	}
	return notificationResult(s.notifications.Dismiss(ctx, user, req.GetNotificationId()))
}

func (s *NotificationServer) MarkAllRead(ctx context.Context, req *pb.MarkAllReadRequest) (*pb.MarkAllReadResponse, error) {
	user, err := identityFromContext(ctx)
	if err != nil {
		return nil, err
	}
	at, err := s.notifications.MarkAllRead(ctx, user, req.ThroughId)
	if err != nil {
		return nil, toGRPCError(err)
	}
	return &pb.MarkAllReadResponse{ReadAt: timestamppb.New(at)}, nil
}

func (s *NotificationServer) Publish(ctx context.Context, req *pb.ApplicationEvent) (*emptypb.Empty, error) {
	if !req.GetOccurredAt().IsValid() {
		return nil, status.Error(codes.InvalidArgument, "invalid event time")
	}
	return notificationResult(s.notifications.Publish(ctx, models.ApplicationEvent{
		ID: req.EventId, RecipientID: req.RecipientId, Code: req.Code, VacancyTitle: req.VacancyTitle,
		ApplicationID: req.ApplicationId, VacancyID: req.VacancyId, OccurredAt: req.OccurredAt.AsTime(),
	}))
}

func (s *NotificationServer) WatchNotifications(_ *emptypb.Empty, stream grpc.ServerStreamingServer[pb.NotificationEvent]) error {
	ctx := stream.Context()
	user, err := identityFromContext(ctx)
	if err != nil {
		return err
	}
	err = s.notifications.Watch(ctx, user, func(event models.NotificationEvent) error {
		return stream.Send(&pb.NotificationEvent{Cursor: event.Cursor, Item: notificationProto(event.Item), Heartbeat: event.Heartbeat})
	})
	if err != nil {
		return toGRPCError(err)
	}
	return nil
}

func identityFromContext(ctx context.Context) (int64, error) {
	user, _, ok := rpcidentity.FromIncomingContext(ctx)
	if !ok {
		return 0, status.Error(codes.Unauthenticated, "invalid user identity")
	}
	return user, nil
}

func toGRPCError(err error) error {
	switch {
	case errors.Is(err, apperrors.ErrInvalidInput):
		return status.Error(codes.InvalidArgument, "invalid input")
	case errors.Is(err, apperrors.ErrNotFound):
		return status.Error(codes.NotFound, "notification not found")
	case errors.Is(err, context.Canceled):
		return status.Error(codes.Canceled, "request canceled")
	case errors.Is(err, context.DeadlineExceeded), rpcerrors.IsPostgresTimeout(err):
		return status.Error(codes.DeadlineExceeded, "request deadline exceeded")
	default:
		return status.Error(codes.Internal, "internal server error")
	}
}
