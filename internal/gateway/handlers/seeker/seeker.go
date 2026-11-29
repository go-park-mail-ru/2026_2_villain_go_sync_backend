package seeker

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	seekerv1 "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/seeker/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/pagination"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/httputil"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/sanitizer"
	authctx "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/security"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/profileimage"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/seekerrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	grpcstatus "google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

type Handler struct {
	seeker seekerv1.SeekerServiceClient
}

func NewHandler(seeker seekerv1.SeekerServiceClient) *Handler {
	return &Handler{seeker: seeker}
}

func (h *Handler) GetSeekerByID(w http.ResponseWriter, r *http.Request) {
	seekerID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || seekerID <= 0 {
		httputil.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	resp, err := h.seeker.GetSeekerProfile(r.Context(), &seekerv1.GetSeekerProfileRequest{
		SeekerId: seekerID,
	})
	if err != nil {
		writeGRPCError(w, err, "seeker not found")
		return
	}
	if resp.GetProfile() == nil {
		httputil.WriteError(w, http.StatusNotFound, "seeker not found")
		return
	}

	httputil.WriteOK(w, http.StatusOK, seekerResponse(resp.GetProfile()))
}

func (h *Handler) UpdateSeeker(w http.ResponseWriter, r *http.Request) {
	ctx, ok := authctx.OutgoingIdentityContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req UpdateSeekerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request")
		return
	}
	if err := req.IsValid(); err != nil {
		httputil.WriteError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}

	career, err := req.CareerDetails.Model(true)
	if err != nil {
		httputil.WriteError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}

	resp, err := h.seeker.UpdateSeekerProfile(ctx, &seekerv1.UpdateSeekerProfileRequest{
		FirstName:         req.FirstName.String(),
		LastName:          req.LastName.String(),
		Phone:             req.Phone.String(),
		Description:       req.Description.String(),
		City:              sanitizer.Ptr(req.City),
		Messenger:         sanitizer.Ptr(req.Messenger),
		ContactEmail:      sanitizer.Ptr(req.ContactEmail),
		PreferredPosition: sanitizer.Ptr(req.PreferredPosition),
		PreferredCities:   sanitizer.Ptr(req.PreferredCities),
		WorkFormat:        sanitizer.Ptr(req.WorkFormat),
		Career:            seekerrpc.CareerInputToProto(career),
	})
	if err != nil {
		writeGRPCError(w, err, "failed to update seeker profile")
		return
	}
	if resp.GetProfile() == nil {
		httputil.WriteError(w, http.StatusInternalServerError, "empty profile response")
		return
	}

	httputil.WriteOK(w, http.StatusOK, seekerResponse(resp.GetProfile()))
}

func (h *Handler) GetSeekerAvatar(w http.ResponseWriter, r *http.Request) {
	seekerID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || seekerID <= 0 {
		httputil.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	resp, err := h.seeker.GetSeekerAvatar(r.Context(), &seekerv1.GetSeekerAvatarRequest{
		SeekerId: seekerID,
	}, grpc.MaxCallRecvMsgSize(profileimage.MaxRPCMessageSize))
	if err != nil {
		writeGRPCError(w, err, "failed to get seeker avatar")
		return
	}

	if len(resp.GetContent()) == 0 {
		httputil.WriteError(w, http.StatusNotFound, "seeker avatar not found")
		return
	}

	contentType := resp.GetContentType()
	if contentType == "" {
		contentType = http.DetectContentType(resp.GetContent())
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Length", strconv.Itoa(len(resp.GetContent())))
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(resp.GetContent()); err != nil {
		slog.Error("failed to write seeker avatar", "seeker_id", seekerID, "error", err)
	}
}

func (h *Handler) UploadSeekerAvatar(w http.ResponseWriter, r *http.Request) {
	ctx, ok := authctx.OutgoingIdentityContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	file, contentType, ok := httputil.OpenProfileImage(w, r, "avatar")
	if !ok {
		return
	}
	defer file.Close()

	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}

	content, err := io.ReadAll(file)
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "failed to read avatar")
		return
	}

	_, err = h.seeker.UploadSeekerAvatar(ctx, &seekerv1.UploadSeekerAvatarRequest{
		Content:     content,
		ContentType: contentType,
	}, grpc.MaxCallSendMsgSize(profileimage.MaxRPCMessageSize))
	if err != nil {
		writeGRPCError(w, err, "failed to upload seeker avatar")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) DeleteSeekerAvatar(w http.ResponseWriter, r *http.Request) {
	ctx, ok := authctx.OutgoingIdentityContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	_, err := h.seeker.DeleteSeekerAvatar(ctx, &emptypb.Empty{})
	if err != nil {
		writeGRPCError(w, err, "failed to delete seeker avatar")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func writeGRPCError(w http.ResponseWriter, err error, fallback string) {
	if httputil.WriteGRPCTransportError(w, err) {
		return
	}

	code := grpcstatus.Code(err)
	message := fallback

	switch code {
	case codes.InvalidArgument:
		httputil.WriteError(w, http.StatusUnprocessableEntity, grpcstatus.Convert(err).Message())
	case codes.Unauthenticated:
		httputil.WriteError(w, http.StatusUnauthorized, "unauthorized")
	case codes.PermissionDenied:
		httputil.WriteError(w, http.StatusForbidden, message)
	case codes.NotFound:
		httputil.WriteError(w, http.StatusNotFound, message)
	case codes.AlreadyExists:
		httputil.WriteError(w, http.StatusConflict, message)
	case codes.ResourceExhausted:
		httputil.WriteError(w, http.StatusRequestEntityTooLarge, message)
	default:
		httputil.WriteError(w, http.StatusInternalServerError, "internal error")
	}
}

func (h *Handler) ListSeekers(w http.ResponseWriter, r *http.Request) {
	role, ok := authctx.RoleFromContext(r.Context())
	if !ok || !role.IsEmployer() {
		httputil.WriteError(w, http.StatusForbidden, "forbidden")
		return
	}

	ctx, ok := authctx.OutgoingIdentityContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	queryParams := r.URL.Query()

	limit := 12
	if queryParams.Has("limit") {
		value, err := strconv.Atoi(queryParams.Get("limit"))
		if err != nil || !pagination.ValidLimit(value) {
			httputil.WriteError(w, http.StatusBadRequest, "invalid limit")
			return
		}
		limit = value
	}

	var cursor *string
	if values, exists := queryParams["cursor"]; exists {
		if len(values) != 1 {
			httputil.WriteError(w, http.StatusBadRequest, "invalid cursor")
			return
		}
		cursor = &values[0]
	}

	resp, err := h.seeker.ListSeekers(ctx, &seekerv1.ListSeekersRequest{
		Query:  queryParams.Get("query"),
		Limit:  int32(limit),
		Cursor: cursor,
	})
	if err != nil {
		writeGRPCError(w, err, "failed to list seekers")
		return
	}
	if resp == nil {
		httputil.WriteError(w, http.StatusInternalServerError, "empty seeker response")
		return
	}

	type seekerItem struct {
		UserID            int64   `json:"user_id"`
		FirstName         string  `json:"first_name"`
		LastName          string  `json:"last_name"`
		PreferredPosition *string `json:"preferred_position"`
		AvatarURL         *string `json:"avatar_url"`
	}

	items := make([]seekerItem, 0, len(resp.GetItems()))
	for _, item := range resp.GetItems() {
		items = append(items, seekerItem{
			UserID:            item.GetUserId(),
			FirstName:         item.GetFirstName(),
			LastName:          item.GetLastName(),
			PreferredPosition: item.PreferredPosition,
			AvatarURL:         item.AvatarUrl,
		})
	}

	httputil.WriteOK(w, http.StatusOK, struct {
		Items      []seekerItem        `json:"items"`
		Pagination pagination.Metadata `json:"pagination"`
	}{
		Items: items,
		Pagination: pagination.Metadata{
			Limit:      limit,
			Total:      resp.GetTotal(),
			NextCursor: resp.NextCursor,
		},
	})
}
