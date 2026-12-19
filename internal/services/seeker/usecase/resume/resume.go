package resume

import (
	"context"
	"errors"
	"fmt"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/apperrors"
	dto "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/resume"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
)

//go:generate mockgen -source=resume.go -destination=mock_repository.go -package=resume
type ResumeRepository interface {
	Create(ctx context.Context, resume models.Resume) (models.Resume, error)
	GetByID(ctx context.Context, id int) (models.Resume, error)
	GetOwnerID(ctx context.Context, id int) (int, error)
	ListBySeekerID(ctx context.Context, seekerID int, filters dto.ListFilters) ([]models.Resume, error)
	ListApplicantResumes(ctx context.Context, seekerID, employerID int, filters dto.ListFilters) ([]models.Resume, error)
	Update(ctx context.Context, input dto.UpdateInput, seekerID int) (models.Resume, error)
	Delete(ctx context.Context, id int, seekerID int) error
	HasApplicantResume(ctx context.Context, resumeID int, employerID int) (bool, error)
	GetForPDF(ctx context.Context, id int) (dto.ResumeData, int, error)
}

type PDFGenerator interface {
	GeneratePDF(resume dto.ResumeData) ([]byte, error)
}

type ResumeUsecase struct {
	resumes      ResumeRepository
	pdfGenerator PDFGenerator
}

func NewResumeUsecase(resumes ResumeRepository, pdfGenerator PDFGenerator) *ResumeUsecase {
	return &ResumeUsecase{resumes: resumes, pdfGenerator: pdfGenerator}
}

func (u *ResumeUsecase) Create(ctx context.Context, userID int, role models.Role, resume models.Resume) (models.Resume, error) {
	if !role.IsSeeker() {
		return models.Resume{}, apperrors.ErrForbidden
	}
	if err := validatePreferences(resume.Preferences); err != nil {
		return models.Resume{}, err
	}
	resume.SeekerID = userID
	return u.resumes.Create(ctx, resume)
}

func (u *ResumeUsecase) GetByID(ctx context.Context, resumeID int, userID int, role models.Role) (models.Resume, error) {
	res, err := u.resumes.GetByID(ctx, resumeID)
	if err != nil {
		return models.Resume{}, err
	}

	if role.IsSeeker() {
		if int64(res.SeekerID) != int64(userID) {
			return models.Resume{}, apperrors.ErrForbidden
		}
	} else if role.IsEmployer() {
		hasAccess, err := u.resumes.HasApplicantResume(ctx, resumeID, userID)
		if err != nil {
			return models.Resume{}, err
		}
		if !hasAccess {
			return models.Resume{}, apperrors.ErrForbidden
		}
	} else {
		return models.Resume{}, apperrors.ErrForbidden
	}
	return res, nil
}

func (u *ResumeUsecase) ListBySeekerID(ctx context.Context, seekerID int, filters dto.ListFilters) ([]models.Resume, error) {
	return u.resumes.ListBySeekerID(ctx, seekerID, filters)
}

func (u *ResumeUsecase) ListAccessible(ctx context.Context, seekerID, userID int, role models.Role, filters dto.ListFilters) ([]models.Resume, error) {
	switch {
	case role.IsSeeker() && userID == seekerID:
		return u.ListBySeekerID(ctx, seekerID, filters)
	case role.IsEmployer():
		return u.resumes.ListApplicantResumes(ctx, seekerID, userID, filters)
	default:
		return nil, apperrors.ErrForbidden
	}
}

func (u *ResumeUsecase) Update(ctx context.Context, userID int, role models.Role, input dto.UpdateInput) (models.Resume, error) {
	if !role.IsSeeker() {
		return models.Resume{}, apperrors.ErrForbidden
	}
	ownerID, err := u.resumes.GetOwnerID(ctx, input.Resume.ID)
	if err != nil {
		return models.Resume{}, err
	}
	if ownerID != userID {
		return models.Resume{}, apperrors.ErrNotOwner
	}
	if err := validatePreferences(input.Resume.Preferences); err != nil {
		return models.Resume{}, err
	}

	res, err := u.resumes.Update(ctx, input, userID)
	if err != nil {
		if errors.Is(err, apperrors.ErrNotFound) {
			return models.Resume{}, apperrors.ErrNotFound
		}
		return models.Resume{}, err
	}
	return res, nil
}

func (u *ResumeUsecase) Delete(ctx context.Context, userID int, role models.Role, id int) error {
	if !role.IsSeeker() {
		return apperrors.ErrForbidden
	}

	err := u.resumes.Delete(ctx, id, userID)
	if err != nil {
		if errors.Is(err, apperrors.ErrNoContent) {
			return apperrors.ErrNoContent
		}
		return err
	}
	return nil
}

func validatePreferences(preferences models.ResumePreferences) error {
	if value := preferences.EmploymentType; value != nil && *value != "" && !value.IsValid() {
		return apperrors.ValidationError("employment_type must be full or part")
	}
	if value := preferences.WorkFormat; value != nil && *value != "" && !value.IsValid() {
		return apperrors.ValidationError("work_format must be office, hybrid or remote")
	}
	if value := preferences.WorkSchedule; value != nil && *value != "" && !value.IsValid() {
		return apperrors.ValidationError("invalid work_schedule")
	}
	return nil
}

func (u *ResumeUsecase) GeneratePDF(ctx context.Context, resumeID int, userID int, role models.Role) ([]byte, error) {
	data, seekerID, err := u.resumes.GetForPDF(ctx, resumeID)
	if err != nil {
		return nil, err
	}

	if role.IsSeeker() {
		if seekerID != userID {
			return nil, apperrors.ErrForbidden
		}
	} else if role.IsEmployer() {
		hasAccess, err := u.resumes.HasApplicantResume(ctx, resumeID, userID)
		if err != nil {
			return nil, err
		}

		if !hasAccess {
			return nil, apperrors.ErrForbidden
		}
	} else {
		return nil, apperrors.ErrForbidden
	}

	pdfData, err := u.pdfGenerator.GeneratePDF(data)
	if err != nil {
		return nil, fmt.Errorf("generate resume PDF: %w", err)
	}

	return pdfData, nil
}
