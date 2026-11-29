package vacancy

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strconv"
	"time"

	vacancyv1 "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/vacancy/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/httputil"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/sanitizer"
	authctx "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/security"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Handler struct {
	vacancy vacancyv1.VacancyServiceClient
}

func NewHandler(vacancyClient vacancyv1.VacancyServiceClient) *Handler {
	return &Handler{vacancy: vacancyClient}
}

type vacancyHTTPResponse struct {
	ID           int64                            `json:"id"`
	Version      int32                            `json:"version"`
	Title        string                           `json:"title"`
	ApplyUntil   *string                          `json:"apply_until,omitempty"`
	CreatedAt    *time.Time                       `json:"created_at,omitempty"`
	UpdatedAt    *time.Time                       `json:"updated_at,omitempty"`
	ChangedAt    *time.Time                       `json:"changed_at,omitempty"`
	Categories   []string                         `json:"categories"`
	Company      *vacancyCompanyHTTPResponse      `json:"company,omitempty"`
	Content      *vacancyContentHTTPResponse      `json:"content,omitempty"`
	Requirements *vacancyRequirementsHTTPResponse `json:"requirements,omitempty"`
	Salary       *vacancySalaryHTTPResponse       `json:"salary,omitempty"`
	Conditions   *vacancyConditionsHTTPResponse   `json:"conditions,omitempty"`
	Location     *vacancyLocationHTTPResponse     `json:"location,omitempty"`
}

type vacancyCompanyHTTPResponse struct {
	EmployerID int64   `json:"employer_id"`
	Name       string  `json:"name"`
	LogoURL    *string `json:"logo_url,omitempty"`
}

type vacancyContentHTTPResponse struct {
	Description      string `json:"description"`
	Responsibilities string `json:"responsibilities"`
}

type vacancyRequirementsHTTPResponse struct {
	Description     string  `json:"description"`
	ExperienceLevel *string `json:"experience_level,omitempty"`
}

type vacancySalaryHTTPResponse struct {
	SalaryFrom *float64 `json:"salary_from,omitempty"`
	SalaryTo   *float64 `json:"salary_to,omitempty"`
	Currency   string   `json:"currency"`
}

type vacancyConditionsHTTPResponse struct {
	Offer          *string `json:"offer,omitempty"`
	EmploymentType *string `json:"employment_type,omitempty"`
	WorkFormat     *string `json:"work_format,omitempty"`
	WorkSchedule   *string `json:"work_schedule,omitempty"`
	WorkHours      *string `json:"work_hours,omitempty"`
}

type vacancyLocationHTTPResponse struct {
	City          *string `json:"city,omitempty"`
	OfficeAddress *string `json:"office_address,omitempty"`
}

type vacancyPageHTTPResponse struct {
	Items      []vacancyHTTPResponse   `json:"items"`
	Pagination *paginationHTTPResponse `json:"pagination,omitempty"`
}

type paginationHTTPResponse struct {
	Limit      int32   `json:"limit"`
	Total      int64   `json:"total"`
	NextCursor *string `json:"next_cursor,omitempty"`
}

type categoryHTTPResponse struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

func newVacancyHTTPResponse(v *vacancyv1.Vacancy) vacancyHTTPResponse {
	if v == nil {
		return vacancyHTTPResponse{}
	}

	result := vacancyHTTPResponse{
		ID:         v.Id,
		Version:    v.Version,
		Title:      v.Title,
		ApplyUntil: v.ApplyUntil,
		CreatedAt:  timestampToTime(v.CreatedAt),
		UpdatedAt:  timestampToTime(v.UpdatedAt),
		ChangedAt:  timestampToTime(v.ChangedAt),
		Categories: v.Categories,
	}

	if v.Company != nil {
		result.Company = &vacancyCompanyHTTPResponse{
			EmployerID: v.Company.EmployerId,
			Name:       v.Company.Name,
			LogoURL:    v.Company.LogoUrl,
		}
	}
	if v.Content != nil {
		result.Content = &vacancyContentHTTPResponse{
			Description:      v.Content.Description,
			Responsibilities: v.Content.Responsibilities,
		}
	}
	if v.Requirements != nil {
		result.Requirements = &vacancyRequirementsHTTPResponse{
			Description:     v.Requirements.Description,
			ExperienceLevel: v.Requirements.ExperienceLevel,
		}
	}
	if v.Salary != nil {
		result.Salary = &vacancySalaryHTTPResponse{
			SalaryFrom: v.Salary.SalaryFrom,
			SalaryTo:   v.Salary.SalaryTo,
			Currency:   v.Salary.Currency,
		}
	}
	if v.Conditions != nil {
		result.Conditions = &vacancyConditionsHTTPResponse{
			Offer:          v.Conditions.Offer,
			EmploymentType: v.Conditions.EmploymentType,
			WorkFormat:     v.Conditions.WorkFormat,
			WorkSchedule:   v.Conditions.WorkSchedule,
			WorkHours:      v.Conditions.WorkHours,
		}
	}
	if v.Location != nil {
		result.Location = &vacancyLocationHTTPResponse{
			City:          v.Location.City,
			OfficeAddress: v.Location.OfficeAddress,
		}
	}

	return result
}

func timestampToTime(ts *timestamppb.Timestamp) *time.Time {
	if ts == nil {
		return nil
	}
	value := ts.AsTime()
	return &value
}

func newVacancyPageHTTPResponse(items []*vacancyv1.Vacancy, page *vacancyv1.Pagination) vacancyPageHTTPResponse {
	result := vacancyPageHTTPResponse{
		Items: make([]vacancyHTTPResponse, 0, len(items)),
	}
	for _, item := range items {
		result.Items = append(result.Items, newVacancyHTTPResponse(item))
	}
	if page != nil {
		result.Pagination = &paginationHTTPResponse{
			Limit:      page.Limit,
			Total:      page.Total,
			NextCursor: page.NextCursor,
		}
	}
	return result
}

func decodeVacancyJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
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

func vacancyListRequest(r *http.Request, limit int) (*int32, *string) {
	l := int32(limit)
	var cursor *string
	if value := r.URL.Query().Get("cursor"); value != "" {
		cursor = &value
	}
	return &l, cursor
}

func writeVacancyGRPCError(w http.ResponseWriter, err error, fallback string) {
	httpStatus := http.StatusInternalServerError
	message := "internal error"

	switch status.Code(err) {
	case codes.InvalidArgument:
		httpStatus, message = http.StatusBadRequest, "invalid request"
	case codes.Unauthenticated:
		httpStatus, message = http.StatusUnauthorized, "unauthorized"
	case codes.PermissionDenied:
		httpStatus, message = http.StatusForbidden, "access denied"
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

	resp, err := h.vacancy.ListVacancies(r.Context(), &vacancyv1.ListVacanciesRequest{
		Limit:  limit,
		Cursor: cursor,
	})
	if err != nil {
		writeVacancyGRPCError(w, err, "failed to list vacancies")
		return
	}
	if resp == nil {
		httputil.WriteError(w, http.StatusInternalServerError, "empty vacancy service response")
		return
	}

	httputil.WriteOK(w, http.StatusOK, newVacancyPageHTTPResponse(resp.Items, resp.Pagination))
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

	resp, err := h.vacancy.GetVacancy(r.Context(), &vacancyv1.GetVacancyRequest{Id: id})
	if err != nil {
		writeVacancyGRPCError(w, err, "vacancy not found")
		return
	}
	if resp == nil || resp.Vacancy == nil {
		httputil.WriteError(w, http.StatusNotFound, "vacancy not found")
		return
	}

	httputil.WriteOK(w, http.StatusOK, newVacancyHTTPResponse(resp.Vacancy))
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

	resp, err := h.vacancy.ListEmployerVacancies(ctx, &vacancyv1.ListEmployerVacanciesRequest{
		Limit:  limit,
		Cursor: cursor,
	})
	if err != nil {
		writeVacancyGRPCError(w, err, "failed to list vacancies")
		return
	}
	if resp == nil {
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
	if err := json.Unmarshal(trimmed, &value); err != nil {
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

	categories := make([]categoryHTTPResponse, 0, len(resp.Categories))
	for _, category := range resp.Categories {
		if category == nil {
			continue
		}
		categories = append(categories, categoryHTTPResponse{
			ID:   category.Id,
			Name: category.Name,
		})
	}
	httputil.WriteOK(w, http.StatusOK, categories)
}

func (h *Handler) ListApplicants(w http.ResponseWriter, r *http.Request) {
	httputil.WriteError(w, http.StatusNotImplemented, "applicant listing is not available through VacancyService")
}

func (h *Handler) ListEmployerApplicants(w http.ResponseWriter, r *http.Request) {
	httputil.WriteError(w, http.StatusNotImplemented, "applicant listing is not available through VacancyService")
}
