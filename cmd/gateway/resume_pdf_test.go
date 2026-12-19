package main

import (
	"bytes"
	"errors"
	"mime"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/apperrors"
	dto "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/resume"
	tokens "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/auth/security"
	resumedelivery "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/seeker/delivery/resume"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/seeker/pdf"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/seeker/usecase/resume"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"go.uber.org/mock/gomock"
)

func TestDownloadResumePDF(t *testing.T) {
	manager, cfg := testConfig(t)
	generator, err := pdf.NewGenerator()
	if err != nil {
		t.Fatal(err)
	}
	data := dto.ResumeData{Title: "Резюме", TargetPosition: "Go developer"}

	for _, tc := range []struct {
		name    string
		id      int
		userID  int64
		role    models.Role
		repoErr error
		code    int
	}{
		{"missing token", 7, 0, "", nil, http.StatusUnauthorized},
		{"invalid id", 0, 10, models.RoleSeeker, nil, http.StatusBadRequest},
		{"owner", 7, 10, models.RoleSeeker, nil, http.StatusOK},
		{"other seeker", 7, 11, models.RoleSeeker, nil, http.StatusForbidden},
		{"employer with application", 25, 20, models.RoleEmployer, nil, http.StatusOK},
		{"employer without application", 7, 21, models.RoleEmployer, nil, http.StatusForbidden},
		{"missing resume", 8, 10, models.RoleSeeker, apperrors.ErrNotFound, http.StatusNotFound},
		{"repository error", 9, 10, models.RoleSeeker, errors.New("database failure"), http.StatusInternalServerError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := resume.NewMockResumeRepository(gomock.NewController(t))
			if tc.userID != 0 && tc.id > 0 {
				viewer := models.ResumeViewer{UserID: int(tc.userID), Role: tc.role}
				if tc.repoErr == nil && !viewer.CanRead(10, tc.userID == 20) {
					tc.repoErr = apperrors.ErrForbidden
				}
				repo.EXPECT().GetForPDF(gomock.Any(), tc.id, viewer).Return(data, tc.repoErr)
			}
			handler := resumedelivery.NewHandler(resume.NewResumeUsecase(repo, generator))
			gw := testGatewayWithResumes(t, cfg, nil, handler)
			id := strconv.Itoa(tc.id)
			req := httptest.NewRequest(http.MethodGet, "/api/resumes/"+id+"/pdf", nil)
			if tc.userID != 0 {
				token, err := manager.Generate(tc.userID, tc.role, tokens.TokenTypeAccess)
				if err != nil {
					t.Fatal(err)
				}
				req.AddCookie(&http.Cookie{Name: "access_token", Value: token})
			}
			rec := httptest.NewRecorder()
			gw.ServeHTTP(rec, req)
			if rec.Code != tc.code {
				t.Fatalf("status = %d, want %d", rec.Code, tc.code)
			}
			header := rec.Header()
			if tc.code != http.StatusOK {
				if header.Get("Content-Type") != "application/json" || header.Get("Content-Disposition") != "" {
					t.Fatalf("unexpected error headers: %v", header)
				}
				return
			}
			if header.Get("Content-Type") != "application/pdf" || header.Get("Cache-Control") != "private, no-store" {
				t.Fatalf("unexpected PDF headers: %v", header)
			}
			disposition, params, err := mime.ParseMediaType(header.Get("Content-Disposition"))
			if err != nil || disposition != "attachment" || params["filename"] != "resume-"+id+".pdf" {
				t.Fatalf("invalid Content-Disposition: %q", header.Get("Content-Disposition"))
			}
			body := rec.Body.Bytes()
			if header.Get("Content-Length") != strconv.Itoa(len(body)) ||
				!bytes.HasPrefix(body, []byte("%PDF-")) || !bytes.HasSuffix(bytes.TrimSpace(body), []byte("%%EOF")) {
				t.Fatalf("invalid PDF response, received %d bytes", len(body))
			}
		})
	}
}
