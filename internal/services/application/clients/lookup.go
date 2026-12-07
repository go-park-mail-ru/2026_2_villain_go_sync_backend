package clients

import (
	"context"
	"fmt"
	"strconv"
	"time"

	seekerpb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/seeker/v1"
	vacancypb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/vacancy/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/apperrors"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/rpcidentity"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const lookupTimeout = 5 * time.Second

type Resumes struct {
	Client seekerpb.ResumeServiceClient
}

func (r Resumes) GetByID(ctx context.Context, resumeID int) (models.Resume, error) {
	id, role, ok := rpcidentity.FromIncomingContext(ctx)
	if !ok || !role.IsSeeker() {
		return models.Resume{}, apperrors.ErrForbidden
	}
	ctx = metadata.NewOutgoingContext(ctx, metadata.Pairs(
		rpcidentity.UserIDKey, strconv.FormatInt(id, 10), rpcidentity.RoleKey, string(role),
	))
	ctx, cancel := context.WithTimeout(ctx, lookupTimeout)
	defer cancel()
	response, err := r.Client.GetResume(ctx, &seekerpb.GetResumeRequest{ResumeId: int64(resumeID)})
	if err != nil {
		return models.Resume{}, lookupError(err)
	}
	result := response.GetResume()
	if result == nil || result.GetId() != int64(resumeID) || result.GetSeekerId() <= 0 || int64(int(result.GetSeekerId())) != result.GetSeekerId() {
		return models.Resume{}, fmt.Errorf("invalid resume lookup response")
	}
	return models.Resume{ID: resumeID, SeekerID: int(result.GetSeekerId())}, nil
}

type Vacancies struct {
	Client vacancypb.VacancyServiceClient
}

func (v Vacancies) GetByID(ctx context.Context, vacancyID int64) (models.Vacancy, error) {
	ctx, cancel := context.WithTimeout(ctx, lookupTimeout)
	defer cancel()
	response, err := v.Client.GetVacancy(ctx, &vacancypb.GetVacancyRequest{Id: vacancyID})
	if err != nil {
		return models.Vacancy{}, lookupError(err)
	}
	result := response.GetVacancy()
	if result == nil || result.GetId() != vacancyID || result.GetVersion() <= 0 {
		return models.Vacancy{}, fmt.Errorf("invalid vacancy lookup response")
	}
	return models.Vacancy{ID: vacancyID, Version: int(result.Version)}, nil
}

func lookupError(err error) error {
	switch status.Code(err) {
	case codes.NotFound:
		return apperrors.ErrNotFound
	case codes.PermissionDenied, codes.Unauthenticated:
		return apperrors.ErrForbidden
	case codes.InvalidArgument:
		return apperrors.ErrInvalidInput
	case codes.Canceled:
		return context.Canceled
	case codes.DeadlineExceeded:
		return context.DeadlineExceeded
	default:
		return err
	}
}
