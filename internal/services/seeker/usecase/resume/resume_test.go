package resume_test

import (
	"context"
	"errors"
	"testing"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/apperrors"
	dto "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/resume"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/seeker/usecase/resume"
	resumeUsecase "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/seeker/usecase/resume"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"go.uber.org/mock/gomock"
)

func TestResumeUsecase_Create_Success(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockRepo := resume.NewMockResumeRepository(ctrl)
	uc := resumeUsecase.NewResumeUsecase(mockRepo)

	input := models.Resume{Title: "Go dev"}
	expectedInRepo := models.Resume{SeekerID: 10, Title: "Go dev"}
	returnedFromRepo := models.Resume{ID: 1, SeekerID: 10, Title: "Go dev"}

	mockRepo.EXPECT().
		Create(gomock.Any(), expectedInRepo).
		Return(returnedFromRepo, nil)

	res, err := uc.Create(context.Background(), 10, models.RoleSeeker, input)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.ID != 1 {
		t.Errorf("expected ID 1, got %d", res.ID)
	}
}

func TestResumeUsecase_Create_Forbidden(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockRepo := resume.NewMockResumeRepository(ctrl)
	uc := resumeUsecase.NewResumeUsecase(mockRepo)

	invalid := models.WorkFormat("unknown")
	_, err := uc.Create(context.Background(), 10, models.RoleEmployer, models.Resume{
		Title: "Go dev", Preferences: models.ResumePreferences{WorkFormat: &invalid},
	})

	if !errors.Is(err, apperrors.ErrForbidden) {
		t.Errorf("expected ErrForbidden, got %v", err)
	}
}

func TestResumeUsecase_GetByID_Success(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockRepo := resume.NewMockResumeRepository(ctrl)
	uc := resumeUsecase.NewResumeUsecase(mockRepo)

	expected := models.Resume{ID: 1, SeekerID: 10, Title: "Go dev"}

	mockRepo.EXPECT().
		GetByID(gomock.Any(), 1).
		Return(expected, nil)

	res, err := uc.GetByID(context.Background(), 1, 10, models.RoleSeeker)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Title != "Go dev" {
		t.Errorf("expected 'Go dev', got %v", res.Title)
	}
}

func TestResumeUsecase_GetByID_NotFound(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockRepo := resume.NewMockResumeRepository(ctrl)
	uc := resumeUsecase.NewResumeUsecase(mockRepo)

	mockRepo.EXPECT().
		GetByID(gomock.Any(), 1).
		Return(models.Resume{}, apperrors.ErrNotFound)

	_, err := uc.GetByID(context.Background(), 1, 10, models.RoleSeeker)

	if !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

func TestResumeUsecase_Update_Success(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockRepo := resume.NewMockResumeRepository(ctrl)
	uc := resumeUsecase.NewResumeUsecase(mockRepo)

	input := dto.UpdateInput{Resume: models.Resume{ID: 1, Title: "Updated"}, ClearSalaryFrom: true}
	expected := models.Resume{ID: 1, SeekerID: 10, Title: "Updated"}

	mockRepo.EXPECT().GetOwnerID(gomock.Any(), 1).Return(10, nil)
	mockRepo.EXPECT().
		Update(gomock.Any(), input, 10).
		Return(expected, nil)

	res, err := uc.Update(context.Background(), 10, models.RoleSeeker, input)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Title != "Updated" {
		t.Errorf("expected 'Updated', got %v", res.Title)
	}
}

func TestResumeUsecase_Update_Forbidden(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockRepo := resume.NewMockResumeRepository(ctrl)
	uc := resumeUsecase.NewResumeUsecase(mockRepo)

	invalid := models.WorkFormat("unknown")
	_, err := uc.Update(context.Background(), 10, models.RoleEmployer, dto.UpdateInput{Resume: models.Resume{
		ID: 1, Preferences: models.ResumePreferences{WorkFormat: &invalid},
	}})

	if !errors.Is(err, apperrors.ErrForbidden) {
		t.Errorf("expected ErrForbidden, got %v", err)
	}
}

func TestResumeUsecase_Delete_Success(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockRepo := resume.NewMockResumeRepository(ctrl)
	uc := resumeUsecase.NewResumeUsecase(mockRepo)

	mockRepo.EXPECT().
		Delete(gomock.Any(), 1, 10).
		Return(nil)

	err := uc.Delete(context.Background(), 10, models.RoleSeeker, 1)

	if err != nil {
		t.Errorf("expected nil, got %v", err)
	}
}

func TestResumeUsecase_Delete_Forbidden(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockRepo := resume.NewMockResumeRepository(ctrl)
	uc := resumeUsecase.NewResumeUsecase(mockRepo)

	err := uc.Delete(context.Background(), 10, models.RoleEmployer, 1)

	if !errors.Is(err, apperrors.ErrForbidden) {
		t.Errorf("expected ErrForbidden, got %v", err)
	}
}

func TestResumeUsecase_Delete_NoContent(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockRepo := resume.NewMockResumeRepository(ctrl)
	uc := resumeUsecase.NewResumeUsecase(mockRepo)

	mockRepo.EXPECT().
		Delete(gomock.Any(), 1, 10).
		Return(apperrors.ErrNoContent)

	err := uc.Delete(context.Background(), 10, models.RoleSeeker, 1)

	if !errors.Is(err, apperrors.ErrNoContent) {
		t.Errorf("expected ErrNoContent, got %v", err)
	}
}

func TestResumePreferenceValidation(t *testing.T) {
	empty := models.WorkFormat("")
	remote := models.WorkFormatRemote
	invalid := models.WorkFormat("unknown")
	for _, tc := range []struct {
		name       string
		workFormat *models.WorkFormat
		wantError  bool
	}{
		{"omitted", nil, false},
		{"empty clears", &empty, false},
		{"valid", &remote, false},
		{"invalid", &invalid, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := resume.NewMockResumeRepository(gomock.NewController(t))
			uc := resumeUsecase.NewResumeUsecase(repo)
			input := dto.UpdateInput{Resume: models.Resume{
				ID: 1, Preferences: models.ResumePreferences{WorkFormat: tc.workFormat},
			}}
			repo.EXPECT().GetOwnerID(gomock.Any(), 1).Return(10, nil)
			if !tc.wantError {
				repo.EXPECT().Update(gomock.Any(), input, 10).Return(input.Resume, nil)
			}
			_, err := uc.Update(context.Background(), 10, models.RoleSeeker, input)
			if tc.wantError {
				if !errors.Is(err, apperrors.ErrInvalidInput) {
					t.Fatalf("expected validation error, got %v", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestResumeUpdateChecksOwnershipBeforePreferences(t *testing.T) {
	invalid := models.WorkFormat("unknown")
	for _, tc := range []struct {
		name            string
		ownerID         int
		lookupErr, want error
	}{
		{"another seeker", 20, nil, apperrors.ErrForbidden},
		{"missing resume", 0, apperrors.ErrNotFound, apperrors.ErrNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := resume.NewMockResumeRepository(gomock.NewController(t))
			repo.EXPECT().GetOwnerID(gomock.Any(), 1).Return(tc.ownerID, tc.lookupErr)
			input := dto.UpdateInput{Resume: models.Resume{
				ID: 1, Preferences: models.ResumePreferences{WorkFormat: &invalid},
			}}
			_, err := resumeUsecase.NewResumeUsecase(repo).Update(context.Background(), 10, models.RoleSeeker, input)
			if !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
		})
	}
}

func TestResumeUsecase_GetByID_EmployerAccess(t *testing.T) {
	dependencyErr := errors.New("access lookup failed")
	for _, tc := range []struct {
		name    string
		allowed bool
		repoErr error
		wantErr error
	}{
		{name: "application exists", allowed: true},
		{name: "no application", wantErr: apperrors.ErrForbidden},
		{name: "lookup error", repoErr: dependencyErr, wantErr: dependencyErr},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := resume.NewMockResumeRepository(gomock.NewController(t))
			repo.EXPECT().GetByID(gomock.Any(), 7).Return(models.Resume{ID: 7, SeekerID: 12}, nil)
			repo.EXPECT().HasApplicantResume(gomock.Any(), 7, 42).Return(tc.allowed, tc.repoErr)

			got, err := resumeUsecase.NewResumeUsecase(repo).GetByID(t.Context(), 7, 42, models.RoleEmployer)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("GetByID() = %v, want %v", err, tc.wantErr)
			}
			if tc.wantErr == nil && got.ID != 7 {
				t.Fatalf("GetByID() returned resume %d, want 7", got.ID)
			}
		})
	}
}
