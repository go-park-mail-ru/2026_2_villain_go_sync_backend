package application

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	applicationv1 "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/application/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/httputil"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/sanitizer"
	auth "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/security"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

//go:generate mockgen -source=handler.go -destination=mock_handler.go -package=application

type ApplicationServiceClient interface {
	CreateApplication(
		ctx context.Context,
		in *applicationv1.CreateApplicationRequest,
		opts ...grpc.CallOption,
	) (*applicationv1.CreateApplicationResponse, error)

	UpdateApplicationStatus(
		ctx context.Context,
		in *applicationv1.UpdateApplicationStatusRequest,
		opts ...grpc.CallOption,
	) (*applicationv1.UpdateApplicationStatusResponse, error)

	ListSeekerApplications(
		ctx context.Context,
		in *applicationv1.ListSeekerApplicationsRequest,
		opts ...grpc.CallOption,
	) (*applicationv1.ListSeekerApplicationsResponse, error)
}

type Handler struct {
	applications ApplicationServiceClient
}

func NewHandler(applications ApplicationServiceClient) *Handler {
	return &Handler{applications: applications}
}

type CreateApplicationRequest struct {
	ResumeID    int     `json:"resume_id"`
	CoverLetter *string `json:"cover_letter"`
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	seekerID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	vacancyID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || vacancyID <= 0 {
		httputil.WriteError(w, http.StatusBadRequest, "invalid vacancy id")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)

	var request CreateApplicationRequest
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&request); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request")
		return
	}

	ctx := withUserMetadata(r.Context(), seekerID, "")

	response, err := h.applications.CreateApplication(ctx, &applicationv1.CreateApplicationRequest{
		VacancyId:   vacancyID,
		ResumeId:    int64(request.ResumeID),
		CoverLetter: request.CoverLetter,
	})
	if err != nil {
		writeGRPCError(w, err, "failed to create application")
		return
	}

	httputil.WriteOK(w, http.StatusCreated, response.GetApplication())
}

type UpdateStatusRequest struct {
	Status     string                `json:"status"`
	ReasonCode *string               `json:"reason_code"`
	Comment    *sanitizer.SafeString `json:"comment"`
}

func (h *Handler) UpdateStatus(w http.ResponseWriter, r *http.Request) {
	employerID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	role, _ := auth.RoleFromContext(r.Context())

	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		httputil.WriteError(w, http.StatusBadRequest, "invalid application id")
		return
	}

	var request UpdateStatusRequest

	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&request); err != nil {
		var maxBytes *http.MaxBytesError
		if errors.As(err, &maxBytes) {
			httputil.WriteError(w, http.StatusRequestEntityTooLarge, "request too large")
		} else {
			httputil.WriteError(w, http.StatusBadRequest, "invalid request")
		}
		return
	}

	grpcStatus, ok := parseApplicationStatus(request.Status)
	if !ok {
		httputil.WriteError(w, http.StatusBadRequest, "invalid application status")
		return
	}

	var reasonCode *applicationv1.RejectionReasonCode
	if request.ReasonCode != nil {
		value, ok := parseRejectionReason(*request.ReasonCode)
		if !ok {
			httputil.WriteError(w, http.StatusBadRequest, "invalid rejection reason")
			return
		}
		reasonCode = &value
	}

	ctx := withUserMetadata(r.Context(), employerID, string(role))

	response, err := h.applications.UpdateApplicationStatus(
		ctx,
		&applicationv1.UpdateApplicationStatusRequest{
			ApplicationId: id,
			Status:        grpcStatus,
			ReasonCode:    reasonCode,
			Comment:       sanitizer.Ptr(request.Comment),
		},
	)
	if err != nil {
		writeGRPCError(w, err, "failed to update application status")
		return
	}

	httputil.WriteOK(w, http.StatusOK, response)
}

func (h *Handler) ListMine(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	role, _ := auth.RoleFromContext(r.Context())

	limit := 20
	if rawLimit := r.URL.Query().Get("limit"); rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil || parsed <= 0 || parsed > 100 {
			httputil.WriteError(w, http.StatusBadRequest, "invalid limit")
			return
		}
		limit = parsed
	}

	var cursor *string
	if rawCursor := r.URL.Query().Get("cursor"); rawCursor != "" {
		cursor = &rawCursor
	}

	ctx := withUserMetadata(r.Context(), userID, string(role))

	response, err := h.applications.ListSeekerApplications(
		ctx,
		&applicationv1.ListSeekerApplicationsRequest{
			Limit:  int32(limit),
			Cursor: cursor,
		},
	)
	if err != nil {
		writeGRPCError(w, err, "failed to list applications")
		return
	}

	httputil.WriteOK(w, http.StatusOK, response)
}

func withUserMetadata(ctx context.Context, userID int64, role string) context.Context {
	pairs := []string{
		"x-user-id", strconv.FormatInt(userID, 10),
	}

	if role != "" {
		pairs = append(pairs, "x-user-role", role)
	}

	return metadata.AppendToOutgoingContext(ctx, pairs...)
}

func parseApplicationStatus(value string) (applicationv1.ApplicationStatusValue, bool) {
	switch value {
	case "created":
		return applicationv1.ApplicationStatusValue_APPLICATION_STATUS_CREATED, true
	case "reviewing":
		return applicationv1.ApplicationStatusValue_APPLICATION_STATUS_REVIEWING, true
	case "interview":
		return applicationv1.ApplicationStatusValue_APPLICATION_STATUS_INTERVIEW, true
	case "offer":
		return applicationv1.ApplicationStatusValue_APPLICATION_STATUS_OFFER, true
	case "rejected":
		return applicationv1.ApplicationStatusValue_APPLICATION_STATUS_REJECTED, true
	default:
		return applicationv1.ApplicationStatusValue_APPLICATION_STATUS_UNSPECIFIED, false
	}
}

func parseRejectionReason(value string) (applicationv1.RejectionReasonCode, bool) {
	switch value {
	case "insufficient_experience":
		return applicationv1.RejectionReasonCode_REJECTION_REASON_INSUFFICIENT_EXPERIENCE, true
	case "skills_mismatch":
		return applicationv1.RejectionReasonCode_REJECTION_REASON_SKILLS_MISMATCH, true
	case "salary_mismatch":
		return applicationv1.RejectionReasonCode_REJECTION_REASON_SALARY_MISMATCH, true
	case "work_format_mismatch":
		return applicationv1.RejectionReasonCode_REJECTION_REASON_WORK_FORMAT_MISMATCH, true
	case "location_mismatch":
		return applicationv1.RejectionReasonCode_REJECTION_REASON_LOCATION_MISMATCH, true
	case "candidate_declined":
		return applicationv1.RejectionReasonCode_REJECTION_REASON_CANDIDATE_DECLINED, true
	case "other":
		return applicationv1.RejectionReasonCode_REJECTION_REASON_OTHER, true
	default:
		return applicationv1.RejectionReasonCode_REJECTION_REASON_UNSPECIFIED, false
	}
}

func writeGRPCError(w http.ResponseWriter, err error, message string) {
	switch status.Code(err) {
	case codes.InvalidArgument:
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
	case codes.Unauthenticated:
		httputil.WriteError(w, http.StatusUnauthorized, "unauthorized")
	case codes.PermissionDenied:
		httputil.WriteError(w, http.StatusForbidden, "forbidden")
	case codes.NotFound:
		httputil.WriteError(w, http.StatusNotFound, err.Error())
	case codes.AlreadyExists:
		httputil.WriteError(w, http.StatusConflict, err.Error())
	case codes.ResourceExhausted:
		httputil.WriteError(w, http.StatusTooManyRequests, err.Error())
	case codes.Unavailable:
		httputil.WriteError(w, http.StatusServiceUnavailable, message)
	default:
		httputil.WriteError(w, http.StatusInternalServerError, message)
	}
}
