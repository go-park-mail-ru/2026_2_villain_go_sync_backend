package grpcdelivery

import (
	"context"
	"errors"
	"strings"
	"time"

	applicationv1 "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/application/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/apperrors"
	applicationdto "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/application"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/pagination"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/rpcerrors"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/rpcidentity"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/seekerrpc"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	grpcstatus "google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const (
	defaultPageSize = 20
	maxPageSize     = 100
)

type ApplicationUsecase interface {
	ListEmployerApplicants(ctx context.Context, employerID int64, role models.Role, query string, params pagination.Params, filters applicationdto.ApplicantFilters) ([]models.Applicant, int64, error)
	ListVacancyApplicants(ctx context.Context, employerID int64, role models.Role, vacancyID int64, query string, params pagination.Params, filters applicationdto.ApplicantFilters) ([]models.Applicant, int64, error)
	Create(ctx context.Context, input applicationdto.CreateApplicationInput) (models.Application, error)
	UpdateStatus(ctx context.Context, role models.Role, input applicationdto.UpdateStatusInput) (models.ApplicationStatusUpdate, error)
	ListBySeeker(ctx context.Context, seekerID int64, role models.Role, params pagination.Params, filters applicationdto.SeekerFilters) ([]models.SeekerApplication, int64, error)
}

type Server struct {
	applicationv1.UnimplementedApplicationServiceServer
	usecase ApplicationUsecase
}

func NewServer(usecase ApplicationUsecase) *Server {
	return &Server{usecase: usecase}
}

func Register(server *grpc.Server, usecase ApplicationUsecase) {
	applicationv1.RegisterApplicationServiceServer(server, NewServer(usecase))
}

func (s *Server) CreateApplication(
	ctx context.Context,
	req *applicationv1.CreateApplicationRequest,
) (*applicationv1.CreateApplicationResponse, error) {
	if req == nil {
		return nil, grpcstatus.Error(codes.InvalidArgument, "request is required")
	}

	seekerID, role, err := identityFromContext(ctx)
	if err != nil {
		return nil, err
	}

	if !role.IsSeeker() {
		return nil, toGRPCError(apperrors.ErrForbidden)
	}

	resumeID := int(req.GetResumeId())
	if resumeID <= 0 || int64(resumeID) != req.GetResumeId() {
		return nil, grpcstatus.Error(codes.InvalidArgument, "resume_id is invalid")
	}

	created, err := s.usecase.Create(ctx, applicationdto.CreateApplicationInput{
		SeekerID:    seekerID,
		VacancyID:   req.GetVacancyId(),
		ResumeID:    resumeID,
		CoverLetter: req.CoverLetter,
	})
	if err != nil {
		return nil, toGRPCError(err)
	}

	return &applicationv1.CreateApplicationResponse{
		Application: toProtoApplication(created),
	}, nil
}

func (s *Server) UpdateApplicationStatus(
	ctx context.Context,
	req *applicationv1.UpdateApplicationStatusRequest,
) (*applicationv1.UpdateApplicationStatusResponse, error) {
	if req == nil {
		return nil, grpcstatus.Error(codes.InvalidArgument, "request is required")
	}

	employerID, role, err := identityFromContext(ctx)
	if err != nil {
		return nil, err
	}

	var input applicationdto.UpdateStatusInput
	input.ApplicationID = req.GetApplicationId()
	input.EmployerID = employerID
	input.Comment = req.Comment

	input.Status, err = parseProtoStatus(input.Status, req.GetStatus())
	if err != nil {
		return nil, err
	}

	if req.ReasonCode != nil {
		input.ReasonCode, err = parseProtoReason(input.ReasonCode, req.GetReasonCode())
		if err != nil {
			return nil, err
		}
	}

	updated, err := s.usecase.UpdateStatus(ctx, role, input)
	if err != nil {
		return nil, toGRPCError(err)
	}

	reasonCode := stringPointer(updated.ReasonCode)
	return &applicationv1.UpdateApplicationStatusResponse{
		ApplicationId: updated.ApplicationID,
		Status: toProtoApplicationStatus(
			string(updated.Value),
			reasonCode,
			updated.StatusComment,
			updated.StatusChangedAt,
		),
	}, nil
}

func (s *Server) ListSeekerApplications(
	ctx context.Context,
	req *applicationv1.ListSeekerApplicationsRequest,
) (*applicationv1.ListSeekerApplicationsResponse, error) {
	if req == nil {
		return nil, grpcstatus.Error(codes.InvalidArgument, "request is required")
	}

	seekerID, role, err := identityFromContext(ctx)
	if err != nil {
		return nil, err
	}

	limit := int(req.GetLimit())
	if limit <= 0 {
		limit = defaultPageSize
	}
	if limit > maxPageSize {
		limit = maxPageSize
	}

	params, err := pagination.NewParams(&limit, req.Cursor)
	if err != nil {
		return nil, grpcstatus.Error(codes.InvalidArgument, err.Error())
	}
	if err := params.SetSort(req.Sort); err != nil {
		return nil, grpcstatus.Error(codes.InvalidArgument, err.Error())
	}
	statuses, err := applicationdto.StatusGroup(req.StatusGroup)
	if err != nil {
		return nil, toGRPCError(err)
	}
	filters := applicationdto.SeekerFilters{Query: req.Query, Statuses: statuses}
	applications, total, err := s.usecase.ListBySeeker(ctx, seekerID, role, params.WithLookahead(), filters)
	if err != nil {
		return nil, toGRPCError(err)
	}
	page, err := pagination.NewPage(applications, params.Limit, total, func(app models.SeekerApplication) pagination.Cursor {
		return pagination.Cursor{Sort: params.Sort, CreatedAt: app.CreatedAt, ID: app.ID}
	})
	if err != nil {
		return nil, toGRPCError(err)
	}
	response := &applicationv1.ListSeekerApplicationsResponse{
		Applications: make([]*applicationv1.SeekerApplication, 0, len(page.Items)),
		Pagination:   protoPagination(page.Pagination),
	}
	for _, app := range page.Items {
		response.Applications = append(response.Applications, toProtoSeekerApplication(app))
	}
	return response, nil
}

func (s *Server) ListEmployerApplicants(ctx context.Context, req *applicationv1.ListEmployerApplicantsRequest) (*applicationv1.ListApplicantsResponse, error) {
	id, role, err := identityFromContext(ctx)
	if err != nil {
		return nil, err
	}
	if req == nil {
		req = &applicationv1.ListEmployerApplicantsRequest{}
	}
	params, err := applicantParams(req.Limit, req.Cursor)
	if err != nil {
		return nil, err
	}
	filters, err := applicationdto.NewApplicantFilters(req.VacancyId, req.AppliedFrom, req.AppliedTo)
	if err != nil {
		return nil, toGRPCError(err)
	}
	items, total, err := s.usecase.ListEmployerApplicants(ctx, id, role, req.GetQuery(), params.WithLookahead(), filters)
	return applicantPage(items, total, params, err)
}

func (s *Server) ListVacancyApplicants(ctx context.Context, req *applicationv1.ListVacancyApplicantsRequest) (*applicationv1.ListApplicantsResponse, error) {
	id, role, err := identityFromContext(ctx)
	if err != nil {
		return nil, err
	}
	if req.GetVacancyId() <= 0 {
		return nil, grpcstatus.Error(codes.InvalidArgument, "invalid vacancy id")
	}
	params, err := applicantParams(req.Limit, req.Cursor)
	if err != nil {
		return nil, err
	}
	filters, err := applicationdto.NewApplicantFilters(nil, req.AppliedFrom, req.AppliedTo)
	if err != nil {
		return nil, toGRPCError(err)
	}
	items, total, err := s.usecase.ListVacancyApplicants(ctx, id, role, req.VacancyId, req.GetQuery(), params.WithLookahead(), filters)
	return applicantPage(items, total, params, err)
}

func applicantParams(limit *int32, cursor *string) (pagination.Params, error) {
	var value *int
	if limit != nil {
		n := int(*limit)
		value = &n
	}
	params, err := pagination.NewParams(value, cursor)
	if err != nil {
		return pagination.Params{}, grpcstatus.Error(codes.InvalidArgument, err.Error())
	}
	if err := params.SetSort(""); err != nil {
		return pagination.Params{}, grpcstatus.Error(codes.InvalidArgument, err.Error())
	}
	return params, nil
}

func applicantPage(items []models.Applicant, total int64, params pagination.Params, err error) (*applicationv1.ListApplicantsResponse, error) {
	if err != nil {
		return nil, toGRPCError(err)
	}
	page, err := pagination.NewPage(items, params.Limit, total, func(app models.Applicant) pagination.Cursor {
		return pagination.Cursor{CreatedAt: app.CreatedAt, ID: app.ApplicationID}
	})
	if err != nil {
		return nil, toGRPCError(err)
	}
	response := &applicationv1.ListApplicantsResponse{
		Items:      make([]*applicationv1.Applicant, 0, len(page.Items)),
		Pagination: protoPagination(page.Pagination),
	}
	for _, item := range page.Items {
		response.Items = append(response.Items, toProtoApplicant(item))
	}
	return response, nil
}

func protoPagination(page pagination.Metadata) *applicationv1.Pagination {
	return &applicationv1.Pagination{Limit: int32(page.Limit), Total: page.Total, NextCursor: page.NextCursor}
}

func identityFromContext(ctx context.Context) (int64, models.Role, error) {
	id, role, ok := rpcidentity.FromIncomingContext(ctx)
	if !ok {
		return 0, "", grpcstatus.Error(codes.Unauthenticated, "invalid user identity")
	}
	return id, role, nil
}

func parseProtoStatus[T ~string](_ T, value applicationv1.ApplicationStatusValue) (T, error) {
	if value < applicationv1.ApplicationStatusValue_APPLICATION_STATUS_CREATED ||
		value > applicationv1.ApplicationStatusValue_APPLICATION_STATUS_REJECTED {
		var zero T
		return zero, grpcstatus.Error(codes.InvalidArgument, "status is invalid")
	}

	name := strings.TrimPrefix(value.String(), "APPLICATION_STATUS_")
	return T(strings.ToLower(name)), nil
}

func parseProtoReason[T ~string](_ *T, value applicationv1.RejectionReasonCode) (*T, error) {
	if value < applicationv1.RejectionReasonCode_REJECTION_REASON_INSUFFICIENT_EXPERIENCE ||
		value > applicationv1.RejectionReasonCode_REJECTION_REASON_OTHER {
		return nil, grpcstatus.Error(codes.InvalidArgument, "reason_code is invalid")
	}

	name := strings.TrimPrefix(value.String(), "REJECTION_REASON_")
	converted := T(strings.ToLower(name))
	return &converted, nil
}

func toProtoApplication(app models.Application) *applicationv1.Application {
	return &applicationv1.Application{
		Id:             app.ID,
		SeekerId:       app.SeekerID,
		VacancyId:      app.VacancyID,
		VacancyVersion: int32(app.VacancyVersion),
		ResumeId:       app.ResumeID,
		CoverLetter:    app.CoverLetter,
		CreatedAt:      timestamppb.New(app.CreatedAt),
		UpdatedAt:      timestamppb.New(app.UpdatedAt),
	}
}

func toProtoSeekerApplication(app models.SeekerApplication) *applicationv1.SeekerApplication {
	return &applicationv1.SeekerApplication{
		Id:          app.ID,
		SeekerId:    app.SeekerID,
		CoverLetter: app.CoverLetter,
		CreatedAt:   timestamppb.New(app.CreatedAt),
		UpdatedAt:   timestamppb.New(app.UpdatedAt),
		Vacancy: &applicationv1.ApplicationVacancyInfo{
			VacancyId:      app.Vacancy.VacancyID,
			VacancyVersion: int32(app.Vacancy.VacancyVersion),
			VacancyTitle:   app.Vacancy.VacancyTitle,
			CompanyName:    app.Vacancy.CompanyName,
		},
		Resume: &applicationv1.ApplicationResumeInfo{
			ResumeId:    app.Resume.ResumeID,
			ResumeTitle: app.Resume.ResumeTitle,
		},
		StatusHistory: toProtoStatusHistory(app.StatusHistory),
		Status: toProtoApplicationStatus(
			string(app.Status.Value),
			stringPointer(app.Status.ReasonCode),
			app.Status.StatusComment,
			app.Status.StatusChangedAt,
		),
	}
}

func toProtoApplicant(app models.Applicant) *applicationv1.Applicant {
	current := &applicationv1.ApplicationStatus{
		Value:         toProtoStatusValue(string(app.Status.Value)),
		ReasonCode:    toProtoReasonCode(stringPointer(app.Status.ReasonCode)),
		StatusComment: app.Status.StatusComment,
	}
	if app.Status.StatusChangedAt != nil {
		current.StatusChangedAt = timestamppb.New(*app.Status.StatusChangedAt)
	}
	return &applicationv1.Applicant{
		ApplicationId: app.ApplicationID, CoverLetter: app.CoverLetter,
		AppliedAt: timestamppb.New(app.AppliedAt), CreatedAt: timestamppb.New(app.CreatedAt), UpdatedAt: timestamppb.New(app.UpdatedAt),
		SeekerId: app.Seeker.SeekerID, FirstName: app.Seeker.FirstName, LastName: app.Seeker.LastName, AvatarUrl: app.Seeker.AvatarURL,
		Vacancy: &applicationv1.ApplicationVacancyInfo{
			VacancyId: app.Vacancy.VacancyID, VacancyTitle: app.Vacancy.VacancyTitle, VacancyVersion: int32(app.Vacancy.VacancyVersion),
		},
		Resume:         &applicationv1.ApplicationResumeInfo{ResumeId: app.Resume.ResumeID, ResumeTitle: app.Resume.ResumeTitle},
		ResumeSnapshot: toProtoResumeSnapshot(app.Resume.Snapshot),
		Status:         current, StatusHistory: toProtoStatusHistory(app.StatusHistory), StatusHistoryId: app.Status.StatusHistoryID, StatusChangedBy: app.Status.StatusChangedBy,
	}
}

func toProtoResumeSnapshot(snapshot *models.ResumeSnapshot) *applicationv1.ApplicationResumeSnapshot {
	if snapshot == nil {
		return nil
	}
	return &applicationv1.ApplicationResumeSnapshot{
		CapturedAt:  timestamppb.New(snapshot.CapturedAt),
		Content:     seekerrpc.ResumeContentToProto(snapshot.Content),
		Preferences: seekerrpc.ResumePreferencesToProto(snapshot.Preferences),
		Career:      seekerrpc.CareerToProto(snapshot.Career),
	}
}

func toProtoStatusHistory(events []models.ApplicationStatus) []*applicationv1.ApplicationStatus {
	history := make([]*applicationv1.ApplicationStatus, len(events))
	for i, event := range events {
		history[i] = toProtoApplicationStatus(string(event.Value), stringPointer(event.ReasonCode), event.StatusComment, event.StatusChangedAt)
	}
	return history
}

func toProtoApplicationStatus(
	value string,
	reasonCode *string,
	comment *string,
	changedAt time.Time,
) *applicationv1.ApplicationStatus {
	return &applicationv1.ApplicationStatus{
		Value:           toProtoStatusValue(value),
		ReasonCode:      toProtoReasonCode(reasonCode),
		StatusComment:   comment,
		StatusChangedAt: timestamppb.New(changedAt),
	}
}

func toProtoStatusValue(value string) applicationv1.ApplicationStatusValue {
	key := enumKey("APPLICATION_STATUS_", value)
	number, ok := applicationv1.ApplicationStatusValue_value[key]
	if !ok {
		return applicationv1.ApplicationStatusValue_APPLICATION_STATUS_UNSPECIFIED
	}
	return applicationv1.ApplicationStatusValue(number)
}

func toProtoReasonCode(value *string) *applicationv1.RejectionReasonCode {
	if value == nil {
		return nil
	}

	number, ok := applicationv1.RejectionReasonCode_value[enumKey("REJECTION_REASON_", *value)]
	if !ok || number == 0 {
		return nil
	}
	result := applicationv1.RejectionReasonCode(number)
	return &result
}

func enumKey(prefix, value string) string {
	value = strings.ToUpper(strings.TrimSpace(value))
	value = strings.TrimPrefix(value, prefix)
	return prefix + value
}

func stringPointer[T ~string](value *T) *string {
	if value == nil {
		return nil
	}
	converted := string(*value)
	return &converted
}

func toGRPCError(err error) error {
	switch {
	case errors.Is(err, apperrors.ErrInvalidInput):
		return grpcstatus.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, apperrors.ErrNotFound), errors.Is(err, apperrors.ErrNotOwner):
		return grpcstatus.Error(codes.NotFound, err.Error())
	case errors.Is(err, apperrors.ErrConflict):
		return grpcstatus.Error(codes.AlreadyExists, err.Error())
	case errors.Is(err, apperrors.ErrFeatureDisabled):
		return rpcerrors.FeatureDisabled()
	case errors.Is(err, apperrors.ErrForbidden):
		return grpcstatus.Error(codes.PermissionDenied, err.Error())
	case errors.Is(err, context.Canceled):
		return grpcstatus.Error(codes.Canceled, "request was canceled")
	case errors.Is(err, context.DeadlineExceeded), rpcerrors.IsPostgresTimeout(err):
		return grpcstatus.Error(codes.DeadlineExceeded, "request deadline exceeded")
	case grpcstatus.Code(err) == codes.Unavailable:
		return grpcstatus.Error(codes.Unavailable, "dependency unavailable")
	default:
		return grpcstatus.Error(codes.Internal, "internal server error")
	}
}
