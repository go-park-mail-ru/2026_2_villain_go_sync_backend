package vacancy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/apperrors"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/jsoncodec"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/rpcerrors"
	"math"
	"net/http"
	"strconv"
	"strings"

	vacancyv1 "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/vacancy/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/httputil"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/sanitizer"
	authctx "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/security"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/structpb"
)

type Handler struct {
	vacancy vacancyv1.VacancyServiceClient
}

func NewHandler(vacancyClient vacancyv1.VacancyServiceClient) *Handler {
	return &Handler{vacancy: vacancyClient}
}

func decodeVacancyJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := jsoncodec.Decode(r.Body, dst); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			httputil.WriteError(w, http.StatusRequestEntityTooLarge, "request too large")
		} else {
			httputil.WriteError(w, http.StatusBadRequest, "invalid request")
		}
		return false
	}
	return true
}

func parseVacancyID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("invalid vacancy id")
	}
	return id, nil
}

func vacancyReadContext(ctx context.Context) context.Context {
	if outgoing, ok := authctx.OutgoingIdentityContext(ctx); ok {
		return outgoing
	}
	return ctx
}

func vacancyListRequest(r *http.Request, limit int) (*int32, *string) {
	l := int32(limit)
	var cursor *string
	if value := r.URL.Query().Get("cursor"); value != "" {
		cursor = &value
	}
	return &l, cursor
}

func writeVacancyGRPCError(w http.ResponseWriter, err error, fallback string) {
	if httputil.WriteGRPCTransportError(w, err) {
		return
	}

	httpStatus := http.StatusInternalServerError
	message := "internal error"

	switch status.Code(err) {
	case codes.InvalidArgument:
		httpStatus, message = http.StatusBadRequest, fallback
	case codes.Unauthenticated:
		httpStatus, message = http.StatusUnauthorized, "unauthorized"
	case codes.PermissionDenied:
		if rpcerrors.IsFeatureDisabled(err) {
			httputil.WriteError(w, http.StatusForbidden, apperrors.ErrFeatureDisabled.Error())
			return
		}
		httpStatus, message = http.StatusForbidden, fallback
	case codes.NotFound:
		httpStatus, message = http.StatusNotFound, fallback
	case codes.AlreadyExists:
		httpStatus, message = http.StatusConflict, fallback
	case codes.FailedPrecondition:
		httpStatus, message = http.StatusConflict, fallback
	case codes.ResourceExhausted:
		httpStatus, message = http.StatusRequestEntityTooLarge, "request too large"
	}

	httputil.WriteError(w, httpStatus, message)
}

func (h *Handler) ListVacancies(w http.ResponseWriter, r *http.Request) {
	params, ok := httputil.ReadPagination(w, r)
	if !ok {
		return
	}
	limit, cursor := vacancyListRequest(r, params.Limit)

	var query *string
	if q := strings.TrimSpace(r.URL.Query().Get("query")); q != "" {
		query = &q
	}

	request := &vacancyv1.ListVacanciesRequest{Limit: limit, Cursor: cursor, Query: query}
	if err := catalogFilters(r.URL.Query(), request); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	resp, err := h.vacancy.ListVacancies(vacancyReadContext(r.Context()), request)
	if err != nil {
		writeVacancyGRPCError(w, err, "failed to list vacancies")
		return
	}
	if resp.GetPagination() == nil {
		httputil.WriteError(w, http.StatusInternalServerError, "empty vacancy service response")
		return
	}

	httputil.WriteOK(w, http.StatusOK, newCatalogPageHTTPResponse(resp.Items, resp.Pagination))
}

func (h *Handler) CreateVacancy(w http.ResponseWriter, r *http.Request) {
	var request CreateVacancyRequest
	if !decodeVacancyJSON(w, r, &request) {
		return
	}

	ctx, ok := authctx.OutgoingIdentityContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	resp, err := h.vacancy.CreateVacancy(ctx, &vacancyv1.CreateVacancyRequest{
		Title:            request.Title.String(),
		Description:      request.Description.String(),
		Responsibilities: request.Responsibilities.String(),
		Requirements:     request.Requirements.String(),
		SalaryFrom:       request.SalaryFrom,
		SalaryTo:         request.SalaryTo,
		Currency:         request.Currency.String(),
		Offer:            sanitizer.Ptr(request.Offer),
		ExperienceLevel:  sanitizer.Ptr(request.ExperienceLevel),
		EmploymentType:   sanitizer.Ptr(request.EmploymentType),
		WorkFormat:       sanitizer.Ptr(request.WorkFormat),
		WorkSchedule:     sanitizer.Ptr(request.WorkSchedule),
		WorkHours:        sanitizer.Ptr(request.WorkHours),
		City:             sanitizer.Ptr(request.City),
		OfficeAddress:    sanitizer.Ptr(request.OfficeAddress),
		CategoryIds:      request.CategoryIDs,
	})
	if err != nil {
		writeVacancyGRPCError(w, err, "failed to create vacancy")
		return
	}
	if resp == nil || resp.Vacancy == nil {
		httputil.WriteError(w, http.StatusInternalServerError, "empty vacancy service response")
		return
	}

	httputil.WriteOK(w, http.StatusCreated, newVacancyHTTPResponse(resp.Vacancy))
}

func (h *Handler) GetByID(w http.ResponseWriter, r *http.Request) {
	id, err := parseVacancyID(r)
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	resp, err := h.vacancy.GetVacancy(vacancyReadContext(r.Context()), &vacancyv1.GetVacancyRequest{Id: id})
	if err != nil {
		writeVacancyGRPCError(w, err, "vacancy not found")
		return
	}
	if resp == nil || resp.Vacancy == nil {
		httputil.WriteError(w, http.StatusNotFound, "vacancy not found")
		return
	}

	httputil.WriteOK(w, http.StatusOK, newVacancyWithFavorite(resp.Vacancy))
}

func (h *Handler) ListVacanciesByEmployer(w http.ResponseWriter, r *http.Request) {
	ctx, ok := authctx.OutgoingIdentityContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	params, ok := httputil.ReadPagination(w, r)
	if !ok {
		return
	}
	limit, cursor := vacancyListRequest(r, params.Limit)

	values := r.URL.Query()
	resp, err := h.vacancy.ListEmployerVacancies(ctx, &vacancyv1.ListEmployerVacanciesRequest{
		Limit: limit, Cursor: cursor, Query: values.Get("query"),
		Applications: values["applications"], Deadline: values["deadline"], Sort: values.Get("sort"),
	})
	if err != nil {
		writeVacancyGRPCError(w, err, "failed to list vacancies")
		return
	}
	if resp.GetPagination() == nil {
		httputil.WriteError(w, http.StatusInternalServerError, "empty vacancy service response")
		return
	}

	httputil.WriteOK(w, http.StatusOK, newVacancyPageHTTPResponse(resp.Items, resp.Pagination))
}

func salaryUpdateFromRaw(raw json.RawMessage) (*vacancyv1.SalaryUpdate, error) {
	if len(raw) == 0 {
		return nil, nil
	}

	trimmed := bytes.TrimSpace(raw)
	if bytes.Equal(trimmed, []byte("null")) {
		return &vacancyv1.SalaryUpdate{
			Change: &vacancyv1.SalaryUpdate_Clear{
				Clear: structpb.NullValue_NULL_VALUE,
			},
		}, nil
	}

	var value float64
	if err := jsoncodec.Unmarshal(trimmed, &value); err != nil {
		return nil, errors.New("salary must be a number or null")
	}
	if math.IsNaN(value) || math.IsInf(value, 0) || value < 0 {
		return nil, errors.New("salary must be a non-negative number")
	}

	return &vacancyv1.SalaryUpdate{
		Change: &vacancyv1.SalaryUpdate_Value{Value: value},
	}, nil
}

func (h *Handler) UpdateVacancy(w http.ResponseWriter, r *http.Request) {
	var request UpdateVacancyRequest
	if !decodeVacancyJSON(w, r, &request) {
		return
	}

	ctx, ok := authctx.OutgoingIdentityContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	vacancyID, err := parseVacancyID(r)
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	salaryFrom, err := salaryUpdateFromRaw(request.SalaryFrom)
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	salaryTo, err := salaryUpdateFromRaw(request.SalaryTo)
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	grpcRequest := &vacancyv1.UpdateVacancyRequest{
		VacancyId:        vacancyID,
		Title:            sanitizer.Ptr(request.Title),
		Description:      sanitizer.Ptr(request.Description),
		Responsibilities: sanitizer.Ptr(request.Responsibilities),
		Requirements:     sanitizer.Ptr(request.Requirements),
		SalaryFrom:       salaryFrom,
		SalaryTo:         salaryTo,
		Currency:         sanitizer.Ptr(request.Currency),
		Offer:            sanitizer.Ptr(request.Offer),
		ExperienceLevel:  sanitizer.Ptr(request.ExperienceLevel),
		EmploymentType:   sanitizer.Ptr(request.EmploymentType),
		WorkFormat:       sanitizer.Ptr(request.WorkFormat),
		WorkSchedule:     sanitizer.Ptr(request.WorkSchedule),
		WorkHours:        sanitizer.Ptr(request.WorkHours),
		City:             sanitizer.Ptr(request.City),
		OfficeAddress:    sanitizer.Ptr(request.OfficeAddress),
	}
	if request.CategoryIDs != nil {
		grpcRequest.CategoryIds = &vacancyv1.CategoryIDs{Ids: *request.CategoryIDs}
	}

	resp, err := h.vacancy.UpdateVacancy(ctx, grpcRequest)
	if err != nil {
		writeVacancyGRPCError(w, err, "failed to update vacancy")
		return
	}
	if resp == nil || resp.Vacancy == nil {
		httputil.WriteError(w, http.StatusInternalServerError, "empty vacancy service response")
		return
	}

	httputil.WriteOK(w, http.StatusOK, newVacancyHTTPResponse(resp.Vacancy))
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	ctx, ok := authctx.OutgoingIdentityContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	vacancyID, err := parseVacancyID(r)
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	_, err = h.vacancy.DeleteVacancy(ctx, &vacancyv1.DeleteVacancyRequest{VacancyId: vacancyID})
	if err != nil {
		writeVacancyGRPCError(w, err, "failed to delete vacancy")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) ListCategories(w http.ResponseWriter, r *http.Request) {
	resp, err := h.vacancy.ListCategories(r.Context(), &emptypb.Empty{})
	if err != nil {
		writeVacancyGRPCError(w, err, "failed to list categories")
		return
	}
	if resp == nil {
		httputil.WriteError(w, http.StatusInternalServerError, "empty vacancy service response")
		return
	}

	categories := make([]models.Category, 0, len(resp.Categories))
	for _, category := range resp.Categories {
		if category == nil {
			continue
		}
		categories = append(categories, models.Category{
			ID:           category.Id,
			Name:         category.Name,
			VacancyCount: category.VacancyCount,
		})
	}
	httputil.WriteOK(w, http.StatusOK, categories)
}
