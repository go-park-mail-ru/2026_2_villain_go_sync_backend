package grpcdelivery

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	applicationv1 "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/application/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/apperrors"
	applicationdto "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/application"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/pagination"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	grpcstatus "google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const (
	userIDMetadataKey   = "x-user-id"
	userRoleMetadataKey = "x-user-role"

	defaultPageSize = 20
	maxPageSize     = 100
)

type ApplicationUsecase interface {
	Create(ctx context.Context, input applicationdto.CreateApplicationInput) (models.Application, error)
	UpdateStatus(ctx context.Context, role models.Role, input applicationdto.UpdateStatusInput) (models.ApplicationStatusUpdate, error)
	ListBySeeker(ctx context.Context, seekerID int64, role models.Role, params pagination.Params) ([]models.SeekerApplication, int64, error)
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

	seekerID, _, err := identityFromContext(ctx, false)
	if err != nil {
		return nil, err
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

	employerID, role, err := identityFromContext(ctx, true)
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

	seekerID, role, err := identityFromContext(ctx, true)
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

	var cursor *pagination.Cursor
	if req.GetCursor() != "" {
		cursor, err = decodeCursor(req.GetCursor())
		if err != nil {
			return nil, grpcstatus.Error(codes.InvalidArgument, "cursor is invalid")
		}
	}

	applications, total, err := s.usecase.ListBySeeker(ctx, seekerID, role, pagination.Params{
		Limit:  limit + 1,
		Cursor: cursor,
	})
	if err != nil {
		return nil, toGRPCError(err)
	}

	hasMore := len(applications) > limit
	if hasMore {
		applications = applications[:limit]
	}

	response := &applicationv1.ListSeekerApplicationsResponse{
		Applications: make([]*applicationv1.SeekerApplication, 0, len(applications)),
		Pagination: &applicationv1.Pagination{
			Limit: int32(limit),
			Total: total,
		},
	}

	for _, app := range applications {
		response.Applications = append(response.Applications, toProtoSeekerApplication(app))
	}

	if hasMore && len(applications) > 0 {
		last := applications[len(applications)-1]
		nextCursor, err := encodeCursor(pagination.Cursor{
			CreatedAt: last.CreatedAt,
			ID:        last.ID,
		})
		if err != nil {
			return nil, grpcstatus.Error(codes.Internal, "failed to encode pagination cursor")
		}
		response.Pagination.NextCursor = &nextCursor
	}

	return response, nil
}

func identityFromContext(ctx context.Context, requireRole bool) (int64, models.Role, error) {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return 0, "", grpcstatus.Error(codes.Unauthenticated, "user identity is missing")
	}

	userIDValues := md.Get(userIDMetadataKey)
	if len(userIDValues) == 0 {
		return 0, "", grpcstatus.Error(codes.Unauthenticated, "user identity is missing")
	}

	userID, err := strconv.ParseInt(strings.TrimSpace(userIDValues[0]), 10, 64)
	if err != nil || userID <= 0 {
		return 0, "", grpcstatus.Error(codes.Unauthenticated, "user identity is invalid")
	}

	var role models.Role
	if requireRole {
		roleValues := md.Get(userRoleMetadataKey)
		if len(roleValues) == 0 || strings.TrimSpace(roleValues[0]) == "" {
			return 0, "", grpcstatus.Error(codes.Unauthenticated, "user role is missing")
		}
		role = models.Role(strings.TrimSpace(roleValues[0]))
	}

	return userID, role, nil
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

func decodeCursor(raw string) (*pagination.Cursor, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return nil, err
	}

	var cursor pagination.Cursor
	if err := json.Unmarshal(decoded, &cursor); err != nil {
		return nil, err
	}
	if cursor.ID <= 0 || cursor.CreatedAt.IsZero() {
		return nil, errors.New("cursor fields are invalid")
	}

	return &cursor, nil
}

func encodeCursor(cursor pagination.Cursor) (string, error) {
	data, err := json.Marshal(cursor)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(data), nil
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
	resumeID := app.Resume.ResumeID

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
			ResumeId:    &resumeID,
			ResumeTitle: app.Resume.ResumeTitle,
		},
		Status: toProtoApplicationStatus(
			string(app.Status.Value),
			stringPointer(app.Status.ReasonCode),
			app.Status.StatusComment,
			app.Status.StatusChangedAt,
		),
	}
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
	case errors.Is(err, apperrors.ErrNotFound):
		return grpcstatus.Error(codes.NotFound, err.Error())
	case errors.Is(err, apperrors.ErrConflict):
		return grpcstatus.Error(codes.AlreadyExists, err.Error())
	case errors.Is(err, apperrors.ErrForbidden), errors.Is(err, apperrors.ErrNotOwner):
		return grpcstatus.Error(codes.PermissionDenied, err.Error())
	case errors.Is(err, context.Canceled):
		return grpcstatus.Error(codes.Canceled, "request was canceled")
	case errors.Is(err, context.DeadlineExceeded):
		return grpcstatus.Error(codes.DeadlineExceeded, "request deadline exceeded")
	default:
		return grpcstatus.Error(codes.Internal, "internal server error")
	}
}
