package company

import (
	"bytes"
	"context"
	"errors"
	"io"

	vacancyv1 "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/vacancy/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/apperrors"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/profileimage"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/rpcerrors"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/rpcidentity"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

type CompanyUsecase interface {
	UpdateEmployer(context.Context, int, models.Role, models.EmployerProfile) (models.EmployerProfile, error)
	UploadEmployerLogo(context.Context, int, models.Role, io.ReadSeeker, string) error
	DeleteEmployerLogo(context.Context, int, models.Role) error
	GetEmployerByID(ctx context.Context, employerID int) (models.EmployerProfile, error)
	GetEmployerLogo(ctx context.Context, userID int) (io.ReadCloser, string, error)
}

type Handler struct {
	vacancyv1.UnimplementedCompanyServiceServer
	usecase CompanyUsecase
}

var _ vacancyv1.CompanyServiceServer = (*Handler)(nil)

func NewHandler(usecase CompanyUsecase) *Handler {
	return &Handler{usecase: usecase}
}

func (h *Handler) GetCompanyProfile(ctx context.Context, req *vacancyv1.GetCompanyProfileRequest) (*vacancyv1.GetCompanyProfileResponse, error) {
	id, err := employerID(req.GetEmployerId())
	if err != nil {
		return nil, err
	}
	profile, err := h.usecase.GetEmployerByID(ctx, id)
	if err != nil {
		return nil, companyRPCError(err, "company profile not found")
	}
	return &vacancyv1.GetCompanyProfileResponse{Profile: toProtoCompanyProfile(profile)}, nil
}

func (h *Handler) GetCompanyLogo(ctx context.Context, req *vacancyv1.GetCompanyLogoRequest) (*vacancyv1.GetCompanyLogoResponse, error) {
	id, err := employerID(req.GetEmployerId())
	if err != nil {
		return nil, err
	}
	body, contentType, err := h.usecase.GetEmployerLogo(ctx, id)
	if err != nil {
		return nil, companyRPCError(err, "company logo not found")
	}

	content, readErr := io.ReadAll(io.LimitReader(body, profileimage.MaxSize+1))
	closeErr := body.Close()
	if readErr != nil {
		return nil, companyRPCError(readErr, "company logo not found")
	}
	if len(content) > profileimage.MaxSize {
		return nil, status.Error(codes.ResourceExhausted, "company logo exceeds 10 MiB")
	}
	if closeErr != nil {
		return nil, companyRPCError(closeErr, "company logo not found")
	}

	return &vacancyv1.GetCompanyLogoResponse{Content: content, ContentType: contentType}, nil
}

func employerID(value int64) (int, error) {
	id := int(value)
	if value <= 0 || int64(id) != value {
		return 0, status.Error(codes.InvalidArgument, "invalid employer id")
	}
	return id, nil
}

func companyRPCError(err error, notFoundMessage string) error {
	switch {
	case errors.Is(err, context.Canceled):
		return status.Error(codes.Canceled, "request canceled")
	case errors.Is(err, context.DeadlineExceeded):
		return status.Error(codes.DeadlineExceeded, "deadline exceeded")
	case errors.Is(err, apperrors.ErrForbidden):
		return status.Error(codes.PermissionDenied, "forbidden")
	case errors.Is(err, apperrors.ErrInvalidInput):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, apperrors.ErrConflict):
		return status.Error(codes.Aborted, "company logo changed")
	case errors.Is(err, apperrors.ErrNotFound):
		return status.Error(codes.NotFound, notFoundMessage)
	case rpcerrors.IsPostgresTimeout(err):
		return status.Error(codes.DeadlineExceeded, "database timeout")
	default:
		return status.Error(codes.Internal, "internal server error")
	}
}

func companyIdentity(ctx context.Context) (int, models.Role, error) {
	id, role, ok := rpcidentity.FromIncomingContext(ctx)
	if !ok || int64(int(id)) != id {
		return 0, "", status.Error(codes.Unauthenticated, "invalid user identity")
	}
	if !role.IsEmployer() {
		return 0, "", status.Error(codes.PermissionDenied, "forbidden")
	}
	return int(id), role, nil
}

func (h *Handler) UpdateCompanyProfile(ctx context.Context, req *vacancyv1.UpdateCompanyProfileRequest) (*vacancyv1.UpdateCompanyProfileResponse, error) {
	id, role, err := companyIdentity(ctx)
	if err != nil {
		return nil, err
	}
	profile, err := h.usecase.UpdateEmployer(ctx, id, role, companyProfileInput(req))
	if err != nil {
		return nil, companyRPCError(err, "company profile not found")
	}
	return &vacancyv1.UpdateCompanyProfileResponse{Profile: toProtoCompanyProfile(profile)}, nil
}

func (h *Handler) UploadCompanyLogo(ctx context.Context, req *vacancyv1.UploadCompanyLogoRequest) (*emptypb.Empty, error) {
	id, role, err := companyIdentity(ctx)
	if err != nil {
		return nil, err
	}
	content := req.GetContent()
	if len(content) > profileimage.MaxSize {
		return nil, status.Error(codes.ResourceExhausted, "company logo exceeds 10 MiB")
	}
	body := bytes.NewReader(content)
	contentType, err := profileimage.DetectContentType(body)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	if err := h.usecase.UploadEmployerLogo(ctx, id, role, body, contentType); err != nil {
		return nil, companyRPCError(err, "company profile not found")
	}
	return &emptypb.Empty{}, nil
}

func (h *Handler) DeleteCompanyLogo(ctx context.Context, _ *emptypb.Empty) (*emptypb.Empty, error) {
	id, role, err := companyIdentity(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.usecase.DeleteEmployerLogo(ctx, id, role); err != nil {
		return nil, companyRPCError(err, "company logo not found")
	}
	return &emptypb.Empty{}, nil
}
