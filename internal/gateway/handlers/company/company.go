package company

import (
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/jsoncodec"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	pb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/vacancy/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/profile"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/httputil"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/security"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/profileimage"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

type Handler struct {
	client pb.CompanyServiceClient
}

func NewHandler(client pb.CompanyServiceClient) *Handler {
	return &Handler{client: client}
}

func (h *Handler) GetPublicEmployer(w http.ResponseWriter, r *http.Request) {
	id, ok := readEmployerID(w, r)
	if !ok {
		return
	}
	response, err := h.client.GetCompanyProfile(r.Context(), &pb.GetCompanyProfileRequest{EmployerId: id})
	if err != nil {
		writeCompanyError(w, err, "employer not found")
		return
	}
	if response.GetProfile() == nil {
		httputil.WriteError(w, http.StatusNotFound, "employer not found")
		return
	}
	httputil.WriteOK(w, http.StatusOK, employerResponse(response.GetProfile()))
}

func (h *Handler) UpdateEmployer(w http.ResponseWriter, r *http.Request) {
	ctx, ok := security.OutgoingIdentityContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var req profile.UpdateEmployerRequest
	if err := jsoncodec.Decode(r.Body, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request")
		return
	}
	if err := req.IsValid(); err != nil {
		httputil.WriteError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	details, err := req.CompanyDetails.Model()
	if err != nil {
		httputil.WriteError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	response, err := h.client.UpdateCompanyProfile(ctx, updateProfileRequest(req, details))
	if err != nil {
		writeCompanyError(w, err, "failed to update employer profile")
		return
	}
	if response.GetProfile() == nil {
		httputil.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}
	httputil.WriteOK(w, http.StatusOK, employerResponse(response.GetProfile()))
}

func (h *Handler) GetEmployerLogo(w http.ResponseWriter, r *http.Request) {
	id, ok := readEmployerID(w, r)
	if !ok {
		return
	}
	response, err := h.client.GetCompanyLogo(r.Context(), &pb.GetCompanyLogoRequest{EmployerId: id},
		grpc.MaxCallRecvMsgSize(profileimage.MaxRPCMessageSize))
	if err != nil {
		writeCompanyError(w, err, "failed to get employer logo")
		return
	}
	content := response.GetContent()
	if len(content) == 0 {
		httputil.WriteError(w, http.StatusNotFound, "failed to get employer logo")
		return
	}
	contentType := response.GetContentType()
	if contentType == "" {
		contentType = http.DetectContentType(content)
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Length", strconv.Itoa(len(content)))
	if _, err := w.Write(content); err != nil {
		slog.ErrorContext(r.Context(), "failed to write employer logo", "user_id", id, "error", err)
	}
}

func (h *Handler) UploadEmployerLogo(w http.ResponseWriter, r *http.Request) {
	ctx, ok := security.OutgoingIdentityContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	file, contentType, ok := httputil.OpenProfileImage(w, r, "logo")
	if !ok {
		return
	}
	defer r.MultipartForm.RemoveAll()
	defer file.Close()

	content, err := io.ReadAll(file)
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "failed to read logo")
		return
	}
	_, err = h.client.UploadCompanyLogo(ctx, &pb.UploadCompanyLogoRequest{Content: content, ContentType: contentType},
		grpc.MaxCallSendMsgSize(profileimage.MaxRPCMessageSize))
	if err != nil {
		writeCompanyError(w, err, "failed to upload employer logo")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) DeleteEmployerLogo(w http.ResponseWriter, r *http.Request) {
	ctx, ok := security.OutgoingIdentityContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if _, err := h.client.DeleteCompanyLogo(ctx, &emptypb.Empty{}); err != nil {
		writeCompanyError(w, err, "failed to delete employer logo")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func readEmployerID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		httputil.WriteError(w, http.StatusBadRequest, "invalid id")
		return 0, false
	}
	return id, true
}

func writeCompanyError(w http.ResponseWriter, err error, fallback string) {
	if httputil.WriteGRPCTransportError(w, err) {
		return
	}

	switch status.Code(err) {
	case codes.InvalidArgument:
		httputil.WriteError(w, http.StatusUnprocessableEntity, status.Convert(err).Message())
	case codes.Unauthenticated:
		httputil.WriteError(w, http.StatusUnauthorized, "unauthorized")
	case codes.PermissionDenied:
		httputil.WriteError(w, http.StatusForbidden, fallback)
	case codes.NotFound:
		httputil.WriteError(w, http.StatusNotFound, fallback)
	case codes.Aborted:
		httputil.WriteError(w, http.StatusConflict, fallback)
	case codes.ResourceExhausted:
		httputil.WriteError(w, http.StatusRequestEntityTooLarge, "image is too large")
	default:
		httputil.WriteError(w, http.StatusInternalServerError, "internal error")
	}
}
