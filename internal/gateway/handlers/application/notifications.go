package application

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"time"

	app "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/application/v1"
	pb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/notification/v1"
	dto "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/notification"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/pagination"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/httputil"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/security"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/jsoncodec"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type NotificationHandler struct {
	client pb.NotificationServiceClient
	views  app.ApplicationViewServiceClient
}

func NewNotificationHandler(client pb.NotificationServiceClient, views app.ApplicationViewServiceClient) *NotificationHandler {
	return &NotificationHandler{client: client, views: views}
}

func notificationContext(w http.ResponseWriter, r *http.Request) (context.Context, bool) {
	w.Header().Set("Cache-Control", "private, no-store")
	ctx, ok := security.OutgoingIdentityContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "unauthorized")
	}
	return ctx, ok
}

func notificationResponse(n *pb.Notification) dto.NotificationResponse {
	result := dto.NotificationResponse{ID: n.Id, UserID: n.UserId, Title: n.Title, Type: n.Type, Text: n.Text,
		CreatedAt: timestamp(n.CreatedAt), ApplicationID: n.ApplicationId, VacancyID: n.VacancyId}
	if n.ReadAt != nil {
		at := timestamp(n.ReadAt)
		result.ReadAt = &at
	}
	return result
}

func (h *NotificationHandler) List(w http.ResponseWriter, r *http.Request) {
	ctx, ok := notificationContext(w, r)
	if !ok {
		return
	}
	limit, cursor, ok := readPage(w, r)
	if !ok {
		return
	}
	request := &pb.ListNotificationsRequest{Limit: limit, Cursor: cursor}
	response, err := h.client.ListNotifications(ctx, request)
	if err != nil {
		writeGRPCError(w, err, "failed to list notifications")
		return
	}
	if response.GetPagination() == nil {
		httputil.WriteError(w, http.StatusInternalServerError, "invalid notifications response")
		return
	}
	items := make([]dto.NotificationResponse, 0, len(response.Items))
	for _, item := range response.Items {
		if item == nil {
			httputil.WriteError(w, http.StatusInternalServerError, "invalid notification")
			return
		}
		items = append(items, notificationResponse(item))
	}
	httputil.WriteOK(w, http.StatusOK, dto.NotificationPage{
		Items: items, ReadThrough: response.ReadThrough,
		Pagination: pagination.Metadata{
			Limit: int(response.Pagination.Limit), Total: response.Pagination.Total, NextCursor: response.Pagination.NextCursor,
		},
	})
}

func (h *NotificationHandler) UnreadCount(w http.ResponseWriter, r *http.Request) {
	ctx, ok := notificationContext(w, r)
	if !ok {
		return
	}
	res, err := h.client.UnreadCount(ctx, &emptypb.Empty{})
	if err != nil {
		writeGRPCError(w, err, "failed to count notifications")
		return
	}
	httputil.WriteOK(w, http.StatusOK, dto.UnreadCountResponse{UnreadCount: res.GetUnreadCount()})
}

func (h *NotificationHandler) Indicators(w http.ResponseWriter, r *http.Request) {
	ctx, ok := notificationContext(w, r)
	if !ok {
		return
	}
	unread, err := h.client.UnreadCount(ctx, &emptypb.Empty{})
	if err != nil {
		writeGRPCError(w, err, "failed to count notifications")
		return
	}
	res, err := h.views.GetIndicators(ctx, &emptypb.Empty{})
	if err != nil {
		writeGRPCError(w, err, "failed to get indicators")
		return
	}
	httputil.WriteOK(w, http.StatusOK, dto.IndicatorsResponse{UnreadNotificationsCount: unread.GetUnreadCount(),
		UnseenApplicationUpdatesCount: res.GetUnseenApplicationUpdatesCount(), NewApplicationsCount: res.GetNewApplicationsCount()})
}

func (h *NotificationHandler) MarkRead(w http.ResponseWriter, r *http.Request) {
	ctx, ok := notificationContext(w, r)
	if !ok {
		return
	}
	id, err := httputil.PathID(r, "id")
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid notification id")
		return
	}
	if _, err = h.client.MarkRead(ctx, &pb.MarkReadRequest{NotificationId: id}); err != nil {
		writeGRPCError(w, err, "notification not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *NotificationHandler) MarkAllRead(w http.ResponseWriter, r *http.Request) {
	ctx, ok := notificationContext(w, r)
	if !ok {
		return
	}
	req := &pb.MarkAllReadRequest{}
	if r.URL.Query().Has("through_id") {
		id, err := strconv.ParseInt(r.URL.Query().Get("through_id"), 10, 64)
		if err != nil || id < 0 {
			httputil.WriteError(w, http.StatusBadRequest, "invalid through_id")
			return
		}
		req.ThroughId = &id
	}
	result, err := h.client.MarkAllRead(ctx, req)
	if err != nil {
		writeGRPCError(w, err, "failed to mark notifications")
		return
	}
	w.Header().Set("X-Read-At", timestamp(result.ReadAt).Format(time.RFC3339Nano))
	w.WriteHeader(http.StatusNoContent)
}

func (h *NotificationHandler) Dismiss(w http.ResponseWriter, r *http.Request) {
	ctx, ok := notificationContext(w, r)
	if !ok {
		return
	}
	id, err := httputil.PathID(r, "id")
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid notification id")
		return
	}
	if _, err = h.client.Dismiss(ctx, &pb.MarkReadRequest{NotificationId: id}); err != nil {
		writeGRPCError(w, err, "notification not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *NotificationHandler) MarkApplicationSeen(w http.ResponseWriter, r *http.Request) {
	ctx, ok := notificationContext(w, r)
	if !ok {
		return
	}
	id, err := httputil.PathID(r, "id")
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid application id")
		return
	}
	request := &app.MarkApplicationSeenRequest{ApplicationId: id}
	if raw := r.URL.Query().Get("through"); raw != "" {
		through, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			httputil.WriteError(w, http.StatusBadRequest, "invalid through")
			return
		}
		request.Through = timestamppb.New(through)
	}
	if _, err = h.views.MarkApplicationSeen(ctx, request); err != nil {
		writeGRPCError(w, err, "application not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *NotificationHandler) Stream(w http.ResponseWriter, r *http.Request) {
	ctx, ok := notificationContext(w, r)
	if !ok {
		return
	}
	req := &emptypb.Empty{}
	raw := r.Header.Get("Last-Event-ID")
	if raw == "" {
		raw = r.URL.Query().Get("after_id")
	}
	if raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id < 0 {
			httputil.WriteError(w, http.StatusBadRequest, "invalid event id")
			return
		}
	}
	expiry, ok := security.AccessExpiry(ctx)
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	ctx, cancel := context.WithDeadline(ctx, expiry)
	defer cancel()
	stream, err := h.client.WatchNotifications(ctx, req)
	if err != nil {
		writeGRPCError(w, err, "failed to open notifications")
		return
	}
	event, err := stream.Recv()
	if err != nil {
		writeGRPCError(w, err, "failed to open notifications")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("X-Accel-Buffering", "no")
	controller := http.NewResponseController(w)
	for {
		kind, data := "ready", []byte("{}")
		if event.Item != nil {
			kind = "notification"
			data, err = jsoncodec.Marshal(notificationResponse(event.Item))
			if err != nil {
				return
			}
		}
		if ctx.Err() != nil {
			return
		}
		_ = controller.SetWriteDeadline(time.Now().Add(30 * time.Second))
		if event.Heartbeat {
			_, err = fmt.Fprint(w, ": keepalive\n\n")
		} else {
			_, err = fmt.Fprintf(w, "id: %d\nevent: %s\ndata: %s\n\n", event.Cursor, kind, data)
		}
		if err != nil {
			return
		}
		if err = controller.Flush(); err != nil {
			return
		}
		event, err = stream.Recv()
		if err != nil {
			return
		}
	}
}
