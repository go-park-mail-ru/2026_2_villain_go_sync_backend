package resume

import (
	"encoding/json"
	"fmt"
	"mime"
	"net/http"
	"strconv"

	pb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/seeker/v1"
	dto "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/resume"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/httputil"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/security"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/seekerrpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"
)

type Handler struct {
	client pb.ResumeServiceClient
}

func NewHandler(client pb.ResumeServiceClient) *Handler {
	return &Handler{client: client}
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	ctx, ok := security.OutgoingIdentityContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	req, ok := readResume(w, r)
	if !ok {
		return
	}
	input, err := req.Model()
	if err != nil {
		httputil.WriteError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	response, err := h.client.CreateResume(ctx, &pb.CreateResumeRequest{
		Resume: seekerrpc.ResumeInputToProto(input), SalaryFrom: input.Preferences.SalaryFrom,
	})
	writeResume(w, http.StatusCreated, response.GetResume(), err, "failed to create resume")
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	ctx, ok := security.OutgoingIdentityContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	id, ok := readID(w, r.PathValue("id"), "invalid id")
	if !ok {
		return
	}
	req, ok := readResume(w, r)
	if !ok {
		return
	}
	input, err := req.Model()
	if err != nil {
		httputil.WriteError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	rpcReq := &pb.UpdateResumeRequest{ResumeId: id, Resume: seekerrpc.ResumeInputToProto(input)}
	if salary := input.Preferences.SalaryFrom; salary != nil {
		rpcReq.SalaryChange = &pb.UpdateResumeRequest_SalaryFrom{SalaryFrom: *salary}
	} else if req.SalaryFrom != nil {
		rpcReq.SalaryChange = &pb.UpdateResumeRequest_ClearSalaryFrom{ClearSalaryFrom: structpb.NullValue_NULL_VALUE}
	}
	response, err := h.client.UpdateResume(ctx, rpcReq)
	writeResume(w, http.StatusOK, response.GetResume(), err, "failed to update resume")
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	ctx, ok := security.OutgoingIdentityContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	id, ok := readID(w, r.PathValue("id"), "invalid id")
	if !ok {
		return
	}
	if _, err := h.client.DeleteResume(ctx, &pb.DeleteResumeRequest{ResumeId: id}); err != nil {
		writeError(w, err, "failed to delete resume")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) GetByID(w http.ResponseWriter, r *http.Request) {
	ctx, ok := security.OutgoingIdentityContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	id, ok := readID(w, r.PathValue("id"), "invalid id")
	if !ok {
		return
	}
	response, err := h.client.GetResume(ctx, &pb.GetResumeRequest{ResumeId: id})
	if status.Code(err) == codes.PermissionDenied {
		httputil.WriteError(w, http.StatusForbidden, "access denied")
		return
	}
	writeResume(w, http.StatusOK, response.GetResume(), err, "resume not found")
}

func (h *Handler) ListBySeekerID(w http.ResponseWriter, r *http.Request) {
	ctx, ok := security.OutgoingIdentityContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	rawID := r.URL.Query().Get("seeker_id")
	if rawID == "" {
		httputil.WriteError(w, http.StatusBadRequest, "seeker_id query param required")
		return
	}
	id, ok := readID(w, rawID, "invalid seeker_id")
	if !ok {
		return
	}
	values := r.URL.Query()
	response, err := h.client.ListResumes(ctx, &pb.ListResumesRequest{
		SeekerId: id, Query: values.Get("query"), Updated: values.Get("updated"), Sort: values.Get("sort"),
	})
	if err != nil {
		writeError(w, err, "access denied")
		return
	}
	items := make([]dto.ResumeResponse, 0, len(response.GetItems()))
	for _, item := range response.GetItems() {
		items = append(items, dto.NewResumeResponse(seekerrpc.ResumeFromProto(item)))
	}
	httputil.WriteOK(w, http.StatusOK, items)
}

func readID(w http.ResponseWriter, raw, message string) (int64, bool) {
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		httputil.WriteError(w, http.StatusBadRequest, message)
		return 0, false
	}
	return id, true
}

func readResume(w http.ResponseWriter, r *http.Request) (dto.UpsertRequest, bool) {
	var req dto.UpsertRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request")
		return req, false
	}
	return req, true
}

func writeResume(w http.ResponseWriter, code int, result *pb.Resume, err error, fallback string) {
	if err != nil {
		writeError(w, err, fallback)
		return
	}
	if result == nil {
		httputil.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}
	httputil.WriteOK(w, code, dto.NewResumeResponse(seekerrpc.ResumeFromProto(result)))
}

func writeError(w http.ResponseWriter, err error, fallback string) {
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
	default:
		httputil.WriteError(w, http.StatusInternalServerError, "internal error")
	}
}

func (h *Handler) DownloadPDF(w http.ResponseWriter, r *http.Request) {
	ctx, ok := security.OutgoingIdentityContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	id, ok := readID(w, r.PathValue("id"), "invalid id")
	if !ok {
		return
	}

	response, err := h.client.GenerateResumePDF(
		ctx,
		&pb.GenerateResumePDFRequest{
			ResumeId: id,
		},
	)

	switch status.Code(err) {
	case codes.PermissionDenied:
		httputil.WriteError(w, http.StatusForbidden, "access denied")
		return
	case codes.NotFound:
		httputil.WriteError(w, http.StatusNotFound, "resume not found")
		return
	}

	if err != nil {
		httputil.WriteError(
			w,
			http.StatusInternalServerError,
			"failed to generate PDF",
		)
		return
	}

	pdfBytes := response.GetPdfData()
	if len(pdfBytes) == 0 {
		httputil.WriteError(
			w,
			http.StatusInternalServerError,
			"empty PDF",
		)
		return
	}

	fileName := fmt.Sprintf("resume-%d.pdf", id)

	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set(
		"Content-Disposition",
		mime.FormatMediaType("attachment", map[string]string{
			"filename": fileName,
		}),
	)
	w.Header().Set("Content-Length", strconv.Itoa(len(pdfBytes)))
	w.Header().Set("Cache-Control", "private, no-store")

	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(pdfBytes)
}
