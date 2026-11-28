package profile_test

import (
	"context"
	"errors"
	"testing"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/apperrors"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/seeker/usecase/profile"
	profileUsecase "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/seeker/usecase/profile"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"go.uber.org/mock/gomock"
)

func TestProfileUsecase_UpdateSeeker_Success(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockRepo := profile.NewMockProfileRepository(ctrl)
	uc := profileUsecase.NewProfileUsecase(mockRepo, nil)

	p := models.SeekerProfile{Profile: models.Profile{UserID: 10}, PersonalInfo: models.SeekerPersonalInfo{FirstName: "Ivan"}}

	mockRepo.EXPECT().
		UpsertSeeker(gomock.Any(), p).
		Return(p, nil)

	res, err := uc.UpdateSeeker(context.Background(), 10, models.RoleSeeker, p)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.PersonalInfo.FirstName != "Ivan" {
		t.Errorf("expected Ivan, got %v", res.PersonalInfo.FirstName)
	}
}

func TestProfileUsecase_UpdateSeeker_Forbidden(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockRepo := profile.NewMockProfileRepository(ctrl)
	uc := profileUsecase.NewProfileUsecase(mockRepo, nil)

	invalid := models.WorkFormat("unknown")
	_, err := uc.UpdateSeeker(context.Background(), 10, models.RoleEmployer, models.SeekerProfile{
		Preferences: models.SeekerPreferences{WorkFormat: &invalid},
	})

	if !errors.Is(err, apperrors.ErrForbidden) {
		t.Errorf("expected ErrForbidden, got %v", err)
	}
}

func TestProfileUsecase_GetSeekerByID_Success(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockRepo := profile.NewMockProfileRepository(ctrl)
	uc := profileUsecase.NewProfileUsecase(mockRepo, nil)

	p := models.SeekerProfile{PersonalInfo: models.SeekerPersonalInfo{FirstName: "Ivan"}}

	mockRepo.EXPECT().
		GetSeekerByID(gomock.Any(), 1).
		Return(p, nil)

	res, err := uc.GetSeekerByID(context.Background(), 1)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.PersonalInfo.FirstName != "Ivan" {
		t.Errorf("expected Ivan, got %v", res.PersonalInfo.FirstName)
	}
}

func TestProfileUsecase_GetSeekerByID_NotFound(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockRepo := profile.NewMockProfileRepository(ctrl)
	uc := profileUsecase.NewProfileUsecase(mockRepo, nil)

	mockRepo.EXPECT().
		GetSeekerByID(gomock.Any(), 1).
		Return(models.SeekerProfile{}, apperrors.ErrNotFound)

	_, err := uc.GetSeekerByID(context.Background(), 1)

	if !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

func TestSeekerProfileChecksOwnershipBeforePreferences(t *testing.T) {
	repo := profile.NewMockProfileRepository(gomock.NewController(t))
	invalid := models.WorkFormat("unknown")
	_, err := profileUsecase.NewProfileUsecase(repo, nil).UpdateSeeker(context.Background(), 10, models.RoleSeeker, models.SeekerProfile{
		Profile:     models.Profile{UserID: 20},
		Preferences: models.SeekerPreferences{WorkFormat: &invalid},
	})
	if !errors.Is(err, apperrors.ErrForbidden) {
		t.Fatalf("expected forbidden, got %v", err)
	}
}
