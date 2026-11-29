package seeker

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	seekerv1 "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/seeker/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/httputil"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/sanitizer"
	authctx "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/security"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	grpcstatus "google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
)

// Handler обрабатывает HTTP-запросы профиля и вызывает User Service по gRPC.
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

	writeProtoOK(w, http.StatusOK, resp.GetProfile())
}

func (h *Handler) UpdateSeeker(w http.ResponseWriter, r *http.Request) {
	ctx, ok := outgoingIdentityContext(r.Context())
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

	career, err := careerInputToProto(func() (any, error) {
		return req.CareerDetails.Model(true)
	})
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
		Career:            career,
	})
	if err != nil {
		writeGRPCError(w, err, "failed to update seeker profile")
		return
	}
	if resp.GetProfile() == nil {
		httputil.WriteError(w, http.StatusInternalServerError, "empty profile response")
		return
	}

	writeProtoOK(w, http.StatusOK, resp.GetProfile())
}

func (h *Handler) GetSeekerAvatar(w http.ResponseWriter, r *http.Request) {
	seekerID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || seekerID <= 0 {
		httputil.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	resp, err := h.seeker.GetSeekerAvatar(r.Context(), &seekerv1.GetSeekerAvatarRequest{
		SeekerId: seekerID,
	})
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
	ctx, ok := outgoingIdentityContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	file, contentType, ok := openProfileImage(w, r, "avatar")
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
	})
	if err != nil {
		writeGRPCError(w, err, "failed to upload seeker avatar")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) DeleteSeekerAvatar(w http.ResponseWriter, r *http.Request) {
	ctx, ok := outgoingIdentityContext(r.Context())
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

// Employer RPC пока отсутствуют в переданном seeker.proto.
// Методы оставлены, чтобы было видно, какие HTTP routes нужно будет подключить
// после добавления EmployerService в proto и генерации его gRPC-клиента.
func (h *Handler) GetPublicEmployer(w http.ResponseWriter, r *http.Request) {
	writeNotImplemented(w, "employer profile")
}

func (h *Handler) UpdateEmployer(w http.ResponseWriter, r *http.Request) {
	writeNotImplemented(w, "employer profile")
}

func (h *Handler) GetEmployerLogo(w http.ResponseWriter, r *http.Request) {
	writeNotImplemented(w, "employer logo")
}

func (h *Handler) UploadEmployerLogo(w http.ResponseWriter, r *http.Request) {
	writeNotImplemented(w, "employer logo")
}

func (h *Handler) DeleteEmployerLogo(w http.ResponseWriter, r *http.Request) {
	writeNotImplemented(w, "employer logo")
}

// outgoingIdentityContext переносит identity из проверенного JWT в gRPC metadata.
// Имена metadata должны совпадать с тем, что читает auth-интерceptor User Service.
func outgoingIdentityContext(ctx context.Context) (context.Context, bool) {
	userID, ok := authctx.UserIDFromContext(ctx)
	if !ok {
		return nil, false
	}

	role, ok := authctx.RoleFromContext(ctx)
	if !ok {
		return nil, false
	}

	ctx = metadata.AppendToOutgoingContext(
		ctx,
		"x-user-id", strconv.FormatInt(userID, 10),
		"x-user-role", fmt.Sprint(role),
	)
	return ctx, true
}

// careerInputToProto преобразует результат существующего Model(true) в protobuf.
// Это временный адаптер: JSON-поля результата Model должны соответствовать
// структуре CareerInput из seeker.proto. При несовпадении лучше написать явный mapper.
func careerInputToProto(build func() (any, error)) (*seekerv1.CareerInput, error) {
	if build == nil {
		return nil, nil
	}

	careerModel, err := build()
	if err != nil {
		return nil, err
	}

	data, err := json.Marshal(careerModel)
	if err != nil {
		return nil, fmt.Errorf("marshal career details: %w", err)
	}

	career := new(seekerv1.CareerInput)
	if err := protojson.Unmarshal(data, career); err != nil {
		return nil, fmt.Errorf("convert career details to protobuf: %w", err)
	}
	return career, nil
}

func writeProtoOK(w http.ResponseWriter, httpStatus int, message proto.Message) {
	data, err := protojson.Marshal(message)
	if err != nil {
		slog.Error("failed to marshal protobuf response", "error", err)
		httputil.WriteError(w, http.StatusInternalServerError, "failed to encode response")
		return
	}

	httputil.WriteOK(w, httpStatus, json.RawMessage(data))
}

func writeGRPCError(w http.ResponseWriter, err error, fallback string) {
	code := grpcstatus.Code(err)
	message := fallback

	switch code {
	case codes.InvalidArgument:
		httputil.WriteError(w, http.StatusUnprocessableEntity, message)
	case codes.Unauthenticated:
		httputil.WriteError(w, http.StatusUnauthorized, "unauthorized")
	case codes.PermissionDenied:
		httputil.WriteError(w, http.StatusForbidden, "forbidden")
	case codes.NotFound:
		httputil.WriteError(w, http.StatusNotFound, message)
	case codes.AlreadyExists:
		httputil.WriteError(w, http.StatusConflict, message)
	case codes.ResourceExhausted:
		httputil.WriteError(w, http.StatusRequestEntityTooLarge, message)
	case codes.Unavailable:
		httputil.WriteError(w, http.StatusServiceUnavailable, message)
	default:
		httputil.WriteError(w, http.StatusInternalServerError, message)
	}
}

func writeNotImplemented(w http.ResponseWriter, resource string) {
	httputil.WriteError(w, http.StatusNotImplemented, resource+" RPC is not implemented yet")
}
