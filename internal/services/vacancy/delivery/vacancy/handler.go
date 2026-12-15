package vacancy

import (
	"context"
	"errors"
	"strings"

	vacancyv1 "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/vacancy/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/apperrors"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/pagination"
	dto "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/vacancy"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/rpcerrors"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/rpcidentity"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

type VacancyUsecase interface {
	Create(ctx context.Context, input dto.CreateVacancyInput) (models.Vacancy, error)
	Update(ctx context.Context, input dto.UpdateVacancyInput) (models.Vacancy, error)
	Delete(ctx context.Context, vacancyID, employerID int64) error
	ListByEmployer(ctx context.Context, employerID int64, params pagination.Params, filters dto.EmployerFilters) ([]models.Vacancy, int64, error)
	ListVacancies(ctx context.Context, params pagination.Params, query string, filters dto.CatalogFilters, viewerID *int64) ([]models.Vacancy, int64, error)
	GetByID(ctx context.Context, id int64, viewerID *int64) (models.Vacancy, error)
	ListCategories(ctx context.Context) ([]models.Category, error)
	AddFavorite(ctx context.Context, userID int64, role models.Role, vacancyID int64) error
	RemoveFavorite(ctx context.Context, userID int64, role models.Role, vacancyID int64) error
	UpsertNote(ctx context.Context, userID int64, role models.Role, vacancyID int64, body string) error
	DeleteNote(ctx context.Context, userID int64, role models.Role, vacancyID int64) error
	ListFavorites(ctx context.Context, userID int64, role models.Role, params pagination.Params) (pagination.Response[models.FavoriteVacancy], error)
}

type Handler struct {
	vacancyv1.UnimplementedVacancyServiceServer
	usecase VacancyUsecase
}

var _ vacancyv1.VacancyServiceServer = (*Handler)(nil)

func NewHandler(usecase VacancyUsecase) *Handler {
	return &Handler{
		usecase: usecase,
	}
}

func (h *Handler) GetVacancy(ctx context.Context, req *vacancyv1.GetVacancyRequest) (*vacancyv1.GetVacancyResponse, error) {
	if req.GetId() <= 0 {
		return nil, status.Error(codes.InvalidArgument, "invalid vacancy id")
	}
	vacancy, err := h.usecase.GetByID(ctx, req.GetId(), seekerViewerID(ctx))
	if err != nil {
		return nil, vacancyRPCError(err)
	}
	return &vacancyv1.GetVacancyResponse{Vacancy: toProtoVacancy(vacancy)}, nil
}

func (h *Handler) ListVacancies(ctx context.Context, req *vacancyv1.ListVacanciesRequest) (*vacancyv1.ListVacanciesResponse, error) {
	if req == nil {
		req = &vacancyv1.ListVacanciesRequest{}
	}
	params, err := vacancyPageParamsFromOptional(req.Limit, req.Cursor)
	if err != nil {
		return nil, err
	}
	filters := dto.CatalogFilters{
		CategoryIDs: req.CategoryIds, WorkFormats: req.WorkFormats, EmploymentTypes: req.EmploymentTypes,
		WorkSchedules: req.WorkSchedules, Experience: req.ExperienceLevels, SalaryFrom: req.SalaryFrom,
		SalaryTo: req.SalaryTo, Currency: models.Currency(req.Currency), Cities: req.Cities,
		CategoryNames: req.CategoryNames, EmployerID: req.EmployerId,
	}
	if err := filters.Validate(); err != nil {
		return nil, vacancyRPCError(err)
	}
	if err := params.SetSort(""); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	vacancies, total, err := h.usecase.ListVacancies(
		ctx,
		params.WithLookahead(),
		strings.TrimSpace(req.GetQuery()), filters, seekerViewerID(ctx),
	)
	if err != nil {
		return nil, vacancyRPCError(err)
	}
	items, page, err := vacancyPage(vacancies, params, total)
	if err != nil {
		return nil, err
	}
	return &vacancyv1.ListVacanciesResponse{Items: items, Pagination: page}, nil
}

func (h *Handler) ListEmployerVacancies(ctx context.Context, req *vacancyv1.ListEmployerVacanciesRequest) (*vacancyv1.ListEmployerVacanciesResponse, error) {
	employerID, err := employerIdentity(ctx)
	if err != nil {
		return nil, err
	}
	if req == nil {
		req = &vacancyv1.ListEmployerVacanciesRequest{}
	}
	params, err := vacancyPageParamsFromOptional(req.Limit, req.Cursor)
	if err != nil {
		return nil, err
	}
	if err := params.SetSort(req.Sort); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	filters := dto.EmployerFilters{Query: req.Query, Applications: req.Applications, Deadline: req.Deadline}
	if err := filters.Validate(); err != nil {
		return nil, vacancyRPCError(err)
	}
	vacancies, total, err := h.usecase.ListByEmployer(ctx, employerID, params.WithLookahead(), filters)
	if err != nil {
		return nil, vacancyRPCError(err)
	}
	items, page, err := vacancyPage(vacancies, params, total)
	if err != nil {
		return nil, err
	}
	return &vacancyv1.ListEmployerVacanciesResponse{Items: items, Pagination: page}, nil
}

func vacancyPageParamsFromOptional(limit *int32, cursor *string) (pagination.Params, error) {
	var pageLimit *int
	if limit != nil {
		value := int(*limit)
		pageLimit = &value
	}
	params, err := pagination.NewParams(pageLimit, cursor)
	if err != nil {
		return pagination.Params{}, status.Error(codes.InvalidArgument, err.Error())
	}
	return params, nil
}

func vacancyPage(vacancies []models.Vacancy, params pagination.Params, total int64) ([]*vacancyv1.Vacancy, *vacancyv1.Pagination, error) {
	page, err := pagination.NewPage(vacancies, params.Limit, total, func(v models.Vacancy) pagination.Cursor {
		return pagination.Cursor{Sort: params.Sort, CreatedAt: v.CreatedAt, ID: v.ID}
	})
	if err != nil {
		return nil, nil, vacancyRPCError(err)
	}
	items := make([]*vacancyv1.Vacancy, len(page.Items))
	for i, vacancy := range page.Items {
		items[i] = toProtoVacancy(vacancy)
	}
	return items, toProtoPagination(page.Pagination), nil
}

func (h *Handler) ListCategories(ctx context.Context, req *emptypb.Empty) (*vacancyv1.ListCategoriesResponse, error) {
	categories, err := h.usecase.ListCategories(ctx)
	if err != nil {
		return nil, vacancyRPCError(err)
	}
	protoCategories := make([]*vacancyv1.Category, 0, len(categories))
	for _, category := range categories {
		protoCategories = append(protoCategories, &vacancyv1.Category{
			Id:           category.ID,
			Name:         category.Name,
			VacancyCount: category.VacancyCount,
		})
	}
	return &vacancyv1.ListCategoriesResponse{Categories: protoCategories}, nil
}

func vacancyRPCError(err error) error {
	switch {
	case errors.Is(err, apperrors.ErrInvalidInput), errors.Is(err, apperrors.ErrCategoryNotFound):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, apperrors.ErrNotFound):
		return status.Error(codes.NotFound, "vacancy not found")
	case errors.Is(err, apperrors.ErrFeatureDisabled):
		return rpcerrors.FeatureDisabled()
	case errors.Is(err, apperrors.ErrForbidden):
		return status.Error(codes.PermissionDenied, "access denied")
	case errors.Is(err, apperrors.ErrConflict):
		return status.Error(codes.FailedPrecondition, "vacancy has changed")
	case errors.Is(err, context.Canceled):
		return status.Error(codes.Canceled, "request canceled")
	case errors.Is(err, context.DeadlineExceeded):
		return status.Error(codes.DeadlineExceeded, "deadline exceeded")
	case rpcerrors.IsPostgresTimeout(err):
		return status.Error(codes.DeadlineExceeded, "database timeout")
	default:
		return status.Error(codes.Internal, "internal server error")
	}
}

func seekerViewerID(ctx context.Context) *int64 {
	id, role, ok := rpcidentity.FromIncomingContext(ctx)
	if ok && role.IsSeeker() {
		return &id
	}
	return nil
}

func vacancyIdentity(ctx context.Context) (int64, models.Role, error) {
	id, role, ok := rpcidentity.FromIncomingContext(ctx)
	if !ok {
		return 0, "", status.Error(codes.Unauthenticated, "invalid user identity")
	}
	return id, role, nil
}

func employerIdentity(ctx context.Context) (int64, error) {
	id, role, err := vacancyIdentity(ctx)
	if err != nil {
		return 0, err
	}
	if !role.IsEmployer() {
		return 0, vacancyRPCError(apperrors.ErrForbidden)
	}
	return id, nil
}

func (h *Handler) CreateVacancy(ctx context.Context, req *vacancyv1.CreateVacancyRequest) (*vacancyv1.CreateVacancyResponse, error) {
	employerID, err := employerIdentity(ctx)
	if err != nil {
		return nil, err
	}
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}
	vacancy, err := h.usecase.Create(ctx, createVacancyInput(employerID, req))
	if err != nil {
		return nil, vacancyRPCError(err)
	}
	return &vacancyv1.CreateVacancyResponse{Vacancy: toProtoVacancy(vacancy)}, nil
}

func (h *Handler) UpdateVacancy(ctx context.Context, req *vacancyv1.UpdateVacancyRequest) (*vacancyv1.UpdateVacancyResponse, error) {
	employerID, err := employerIdentity(ctx)
	if err != nil {
		return nil, err
	}
	if req.GetVacancyId() <= 0 {
		return nil, status.Error(codes.InvalidArgument, "invalid vacancy id")
	}
	input, err := updateVacancyInput(employerID, req)
	if err != nil {
		return nil, vacancyRPCError(err)
	}
	vacancy, err := h.usecase.Update(ctx, input)
	if err != nil {
		return nil, vacancyRPCError(err)
	}
	return &vacancyv1.UpdateVacancyResponse{Vacancy: toProtoVacancy(vacancy)}, nil
}

func (h *Handler) DeleteVacancy(ctx context.Context, req *vacancyv1.DeleteVacancyRequest) (*emptypb.Empty, error) {
	employerID, err := employerIdentity(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.usecase.Delete(ctx, req.GetVacancyId(), employerID); err != nil {
		return nil, vacancyRPCError(err)
	}
	return &emptypb.Empty{}, nil
}
