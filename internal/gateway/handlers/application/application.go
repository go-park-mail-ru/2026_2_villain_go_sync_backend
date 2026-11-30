package application

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/apperrors"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/rpcerrors"
	"net/http"
	"net/url"
	"strconv"

	applicationv1 "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/application/v1"
	dto "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/application"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/pagination"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/httputil"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/sanitizer"
	auth "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/security"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Handler struct {
	applications applicationv1.ApplicationServiceClient
}

func NewHandler(applications applicationv1.ApplicationServiceClient) *Handler {
	return &Handler{applications: applications}
}

type CreateApplicationRequest struct {
	ResumeID    int     `json:"resume_id"`
	CoverLetter *string `json:"cover_letter"`
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	ctx, ok := auth.OutgoingIdentityContext(r.Context())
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

	response, err := h.applications.CreateApplication(ctx, &applicationv1.CreateApplicationRequest{
		VacancyId:   vacancyID,
		ResumeId:    int64(request.ResumeID),
		CoverLetter: request.CoverLetter,
	})
	if err != nil {
		writeGRPCError(w, err, "failed to create application")
		return
	}

	if response.GetApplication() == nil {
		httputil.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}
	httputil.WriteOK(w, http.StatusCreated, applicationResponse(response.GetApplication()))
}

type UpdateStatusRequest struct {
	Status     string                `json:"status"`
	ReasonCode *string               `json:"reason_code"`
	Comment    *sanitizer.SafeString `json:"comment"`
}

func (h *Handler) UpdateStatus(w http.ResponseWriter, r *http.Request) {
	ctx, ok := auth.OutgoingIdentityContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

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

	if response == nil || response.GetStatus() == nil {
		httputil.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}
	httputil.WriteOK(w, http.StatusOK, dto.ApplicationStatusUpdateResponse{
		ApplicationID: response.GetApplicationId(), ApplicationStatusResponse: statusResponse(response.GetStatus()),
	})
}

func (h *Handler) ListMine(w http.ResponseWriter, r *http.Request) {
	ctx, ok := auth.OutgoingIdentityContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	limit, cursor, ok := readPage(w, r)
	if !ok {
		return
	}
	values := r.URL.Query()
	response, err := h.applications.ListSeekerApplications(ctx, &applicationv1.ListSeekerApplicationsRequest{
		Limit: *limit, Cursor: cursor, Query: values.Get("query"), StatusGroup: values.Get("status_group"), Sort: values.Get("sort"),
	})
	if err != nil {
		writeGRPCError(w, err, "failed to list applications")
		return
	}
	if response.GetPagination() == nil {
		httputil.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}

	items := make([]dto.SeekerApplicationResponse, 0, len(response.GetApplications()))
	for _, application := range response.GetApplications() {
		items = append(items, seekerApplicationResponse(application))
	}
	httputil.WriteOK(w, http.StatusOK, pagination.Response[dto.SeekerApplicationResponse]{
		Items: items, Pagination: paginationResponse(response.GetPagination()),
	})
}

func (h *Handler) ListEmployerApplicants(w http.ResponseWriter, r *http.Request) {
	h.listApplicants(w, r, func(ctx context.Context, limit *int32, cursor *string, values url.Values) (*applicationv1.ListApplicantsResponse, error) {
		request := &applicationv1.ListEmployerApplicantsRequest{
			Limit: limit, Cursor: cursor, Query: values.Get("query"),
			AppliedFrom: values.Get("applied_from"), AppliedTo: values.Get("applied_to"),
		}
		if raw := values.Get("vacancy_id"); raw != "" {
			id, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || id <= 0 {
				return nil, status.Error(codes.InvalidArgument, "invalid vacancy_id")
			}
			request.VacancyId = &id
		}
		return h.applications.ListEmployerApplicants(ctx, request)
	})
}

func (h *Handler) ListVacancyApplicants(w http.ResponseWriter, r *http.Request) {
	h.listApplicants(w, r, func(ctx context.Context, limit *int32, cursor *string, values url.Values) (*applicationv1.ListApplicantsResponse, error) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id <= 0 {
			return nil, status.Error(codes.InvalidArgument, "invalid vacancy id")
		}
		return h.applications.ListVacancyApplicants(ctx, &applicationv1.ListVacancyApplicantsRequest{
			VacancyId: id, Limit: limit, Cursor: cursor, Query: values.Get("query"),
			AppliedFrom: values.Get("applied_from"), AppliedTo: values.Get("applied_to"),
		})
	})
}

func (h *Handler) listApplicants(w http.ResponseWriter, r *http.Request, list func(context.Context, *int32, *string, url.Values) (*applicationv1.ListApplicantsResponse, error)) {
	ctx, ok := auth.OutgoingIdentityContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	limit, cursor, ok := readPage(w, r)
	if !ok {
		return
	}
	response, err := list(ctx, limit, cursor, r.URL.Query())
	if err != nil {
		writeGRPCError(w, err, "failed to list applicants")
		return
	}
	if response.GetPagination() == nil {
		httputil.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}
	items := make([]dto.ApplicantResponse, 0, len(response.GetItems()))
	for _, item := range response.GetItems() {
		items = append(items, applicantResponse(item))
	}
	httputil.WriteOK(w, http.StatusOK, pagination.Response[dto.ApplicantResponse]{
		Items: items, Pagination: paginationResponse(response.GetPagination()),
	})
}

func readPage(w http.ResponseWriter, r *http.Request) (*int32, *string, bool) {
	params, ok := httputil.ReadPagination(w, r)
	if !ok {
		return nil, nil, false
	}
	limit := int32(params.Limit)
	var cursor *string
	if params.Cursor != nil {
		value := r.URL.Query().Get("cursor")
		cursor = &value
	}
	return &limit, cursor, true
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
	if httputil.WriteGRPCTransportError(w, err) {
		return
	}

	switch status.Code(err) {
	case codes.InvalidArgument:
		httputil.WriteError(w, http.StatusBadRequest, status.Convert(err).Message())
	case codes.Unauthenticated:
		httputil.WriteError(w, http.StatusUnauthorized, "unauthorized")
	case codes.PermissionDenied:
		if rpcerrors.IsFeatureDisabled(err) {
			httputil.WriteError(w, http.StatusForbidden, apperrors.ErrFeatureDisabled.Error())
			return
		}
		httputil.WriteError(w, http.StatusForbidden, message)
	case codes.NotFound:
		httputil.WriteError(w, http.StatusNotFound, message)
	case codes.AlreadyExists:
		httputil.WriteError(w, http.StatusConflict, message)
	case codes.ResourceExhausted:
		httputil.WriteError(w, http.StatusTooManyRequests, err.Error())
	default:
		httputil.WriteError(w, http.StatusInternalServerError, "internal error")
	}
}
