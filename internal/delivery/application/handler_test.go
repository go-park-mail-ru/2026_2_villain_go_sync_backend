package application_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/delivery/application"
	dto "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/application"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/pagination"
	auth "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/security"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"go.uber.org/mock/gomock"
)

func TestHandler_Create_Success(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockUC := application.NewMockApplicationUsecase(ctrl)
	h := application.NewHandler(mockUC)

	mockUC.EXPECT().
		Create(gomock.Any(), gomock.Any()).
		DoAndReturn(func(ctx context.Context, input dto.CreateApplicationInput) (models.Application, error) {
			if input.SeekerID != 10 || input.VacancyID != 5 || input.ResumeID != 3 {
				t.Errorf("unexpected IDs in input: %+v", input)
			}
			if input.CoverLetter == nil || *input.CoverLetter != "Hello" {
				t.Errorf("expected cover letter 'Hello', got %v", input.CoverLetter)
			}
			return models.Application{ID: 1, SeekerID: input.SeekerID}, nil
		})

	body := `{"resume_id": 3, "cover_letter": "Hello"}`
	req := httptest.NewRequest(http.MethodPost, "/api/vacancies/5/applications", bytes.NewBufferString(body))
	req.SetPathValue("id", "5")

	ctx := auth.WithUserID(req.Context(), 10)
	ctx = auth.WithRole(ctx, models.RoleSeeker)
	req = req.WithContext(ctx)

	rec := httptest.NewRecorder()
	h.Create(rec, req)

	if rec.Code != http.StatusCreated {
		t.Errorf("expected 201, got %d; body: %s", rec.Code, rec.Body.String())
	}
	if !bytes.Contains(rec.Body.Bytes(), []byte(`"seeker_id":10`)) {
		t.Errorf("missing seeker_id in response: %s", rec.Body.String())
	}
}

func TestHandler_Create_Unauthorized(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockUC := application.NewMockApplicationUsecase(ctrl)
	h := application.NewHandler(mockUC)

	req := httptest.NewRequest(http.MethodPost, "/api/vacancies/5/applications", nil)
	rec := httptest.NewRecorder()

	h.Create(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", rec.Code)
	}
}

func TestHandler_Create_InvalidVacancyID(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockUC := application.NewMockApplicationUsecase(ctrl)
	h := application.NewHandler(mockUC)

	req := httptest.NewRequest(http.MethodPost, "/api/vacancies/abc/applications", nil)
	req.SetPathValue("id", "abc")

	ctx := auth.WithUserID(req.Context(), 10)
	req = req.WithContext(ctx)

	rec := httptest.NewRecorder()
	h.Create(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", rec.Code)
	}
}

func TestListMinePagination(t *testing.T) {
	mockUC := application.NewMockApplicationUsecase(gomock.NewController(t))
	mockUC.EXPECT().ListBySeeker(gomock.Any(), int64(10), models.RoleSeeker, pagination.Params{Limit: 6}).
		Return(nil, int64(6), nil)
	req := httptest.NewRequest(http.MethodGet, "/api/seeker/applications?limit=5", nil)
	ctx := auth.WithRole(auth.WithUserID(req.Context(), 10), models.RoleSeeker)
	rec := httptest.NewRecorder()
	application.NewHandler(mockUC).ListMine(rec, req.WithContext(ctx))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	for _, part := range []string{`"items":[]`, `"limit":5`, `"total":6`, `"next_cursor":null`} {
		if !bytes.Contains(rec.Body.Bytes(), []byte(part)) {
			t.Errorf("missing %s in %s", part, rec.Body.String())
		}
	}
}
