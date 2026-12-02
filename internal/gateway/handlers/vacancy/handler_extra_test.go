package vacancy_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	pb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/vacancy/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/handlers/vacancy"
	auth "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/security"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

func TestMoreVacancyHandler_GetByID(t *testing.T) {
	tests := []struct {
		name   string
		id     string
		err    error
		status int
	}{
		{"found", "7", nil, http.StatusOK},
		{"missing", "7", status.Error(codes.NotFound, "not found"), http.StatusNotFound},
		{"invalid ID", "abc", nil, http.StatusBadRequest},
		{"zero ID", "0", nil, http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := &fakeVacancyClient{}
			h := vacancy.NewHandler(client)
			if tt.status != http.StatusBadRequest {
				client.get = func(_ context.Context, req *pb.GetVacancyRequest) (*pb.GetVacancyResponse, error) {
					if req.GetId() != 7 {
						t.Errorf("id = %d, want 7", req.GetId())
					}
					return &pb.GetVacancyResponse{Vacancy: &pb.Vacancy{Id: 7, Title: "Go developer"}}, tt.err
				}
			}
			req := httptest.NewRequest(http.MethodGet, "/api/vacancies/"+tt.id, nil)
			req.SetPathValue("id", tt.id)
			rec := httptest.NewRecorder()
			h.GetByID(rec, req)
			if rec.Code != tt.status {
				t.Fatalf("want %d, got %d: %s", tt.status, rec.Code, rec.Body.String())
			}
			if tt.status == http.StatusOK && !bytes.Contains(rec.Body.Bytes(), []byte(`"title":"Go developer"`)) {
				t.Errorf("title missing from response: %s", rec.Body.String())
			}
		})
	}
}

func TestMoreVacancyHandler_ListByEmployer(t *testing.T) {
	tests := []struct {
		name       string
		authorized bool
		err        error
		status     int
	}{
		{"unauthorized", false, nil, http.StatusUnauthorized},
		{"success", true, nil, http.StatusOK},
		{"forbidden", true, status.Error(codes.PermissionDenied, "forbidden"), http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := &fakeVacancyClient{}
			h := vacancy.NewHandler(client)
			req := httptest.NewRequest(http.MethodGet, "/api/employer/vacancies?limit=5", nil)
			if tt.authorized {
				req = req.WithContext(auth.WithRole(auth.WithUserID(req.Context(), 12), models.RoleEmployer))
				client.listEmployer = func(ctx context.Context, req *pb.ListEmployerVacanciesRequest) (*pb.ListEmployerVacanciesResponse, error) {
					checkEmployerMetadata(t, ctx)
					if req.GetLimit() != 5 {
						t.Errorf("limit = %d, want 5", req.GetLimit())
					}
					return &pb.ListEmployerVacanciesResponse{
						Items:      []*pb.Vacancy{{Id: 7, Title: "Go developer"}},
						Pagination: &pb.Pagination{Limit: 5, Total: 6},
					}, tt.err
				}
			}
			rec := httptest.NewRecorder()
			h.ListVacanciesByEmployer(rec, req)
			if rec.Code != tt.status {
				t.Fatalf("want %d, got %d: %s", tt.status, rec.Code, rec.Body.String())
			}
			if tt.status == http.StatusOK {
				for _, part := range []string{`"items":[`, `"id":7`, `"limit":5`, `"total":6`} {
					if !bytes.Contains(rec.Body.Bytes(), []byte(part)) {
						t.Errorf("missing %s in %s", part, rec.Body.String())
					}
				}
			}
		})
	}
}

func TestMoreVacancyHandler_Create(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		authorized bool
		ucErr      error
		status     int
		call       bool
	}{
		{"invalid JSON", "{oops", true, nil, http.StatusBadRequest, false},
		{"unauthorized", `{"title":"Go dev"}`, false, nil, http.StatusUnauthorized, false},
		{"success", `{"title":"Go dev","description":"desc","currency":"RUB","category_ids":[1]}`, true, nil, http.StatusCreated, true},
		{"forbidden", `{"title":"Go dev"}`, true, status.Error(codes.PermissionDenied, "forbidden"), http.StatusForbidden, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := &fakeVacancyClient{}
			h := vacancy.NewHandler(client)
			req := httptest.NewRequest(http.MethodPost, "/api/vacancies", bytes.NewBufferString(tt.body))
			if tt.authorized {
				req = req.WithContext(auth.WithRole(auth.WithUserID(req.Context(), 12), models.RoleEmployer))
			}
			if tt.call {
				client.create = func(ctx context.Context, req *pb.CreateVacancyRequest) (*pb.CreateVacancyResponse, error) {
					checkEmployerMetadata(t, ctx)
					if req.GetTitle() != "Go dev" {
						t.Errorf("unexpected request: %v", req)
					}
					return &pb.CreateVacancyResponse{Vacancy: &pb.Vacancy{Id: 7, Title: req.GetTitle()}}, tt.ucErr
				}
			}
			rec := httptest.NewRecorder()
			h.CreateVacancy(rec, req)
			if rec.Code != tt.status {
				t.Fatalf("want %d, got %d: %s", tt.status, rec.Code, rec.Body.String())
			}
		})
	}
}

func TestMoreVacancyHandler_Update(t *testing.T) {
	tests := []struct {
		name           string
		id             string
		body           string
		authorized     bool
		wantStatus     int
		call           bool
		ucErr          error
		salaryProvided bool
		salaryNil      bool
	}{
		{name: "unauthorized", id: "7", body: `{}`, wantStatus: http.StatusUnauthorized},
		{name: "invalid JSON", id: "7", body: "{oops", authorized: true, wantStatus: http.StatusBadRequest},
		{name: "invalid ID", id: "abc", body: `{}`, authorized: true, wantStatus: http.StatusBadRequest},
		{name: "invalid salary", id: "7", body: `{"salary_from":"bad"}`, authorized: true, wantStatus: http.StatusBadRequest},
		{name: "success without salary update", id: "7", body: `{"title":"Updated"}`, authorized: true, wantStatus: http.StatusOK, call: true},
		{name: "salary set", id: "7", body: `{"salary_from":35000}`, authorized: true, wantStatus: http.StatusOK, call: true, salaryProvided: true},
		{name: "salary cleared", id: "7", body: `{"salary_from":null}`, authorized: true, wantStatus: http.StatusOK, call: true, salaryProvided: true, salaryNil: true},
		{name: "forbidden", id: "7", body: `{}`, authorized: true, wantStatus: http.StatusForbidden, call: true, ucErr: status.Error(codes.PermissionDenied, "forbidden")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := &fakeVacancyClient{}
			h := vacancy.NewHandler(client)
			req := httptest.NewRequest(http.MethodPatch, "/api/vacancies/"+tt.id, bytes.NewBufferString(tt.body))
			req.SetPathValue("id", tt.id)
			if tt.authorized {
				req = req.WithContext(auth.WithRole(auth.WithUserID(req.Context(), 12), models.RoleEmployer))
			}
			if tt.call {
				client.update = func(ctx context.Context, req *pb.UpdateVacancyRequest) (*pb.UpdateVacancyResponse, error) {
					checkEmployerMetadata(t, ctx)
					if req.GetVacancyId() != 7 || (req.SalaryFrom != nil) != tt.salaryProvided {
						t.Errorf("unexpected request: %v", req)
					}
					if tt.salaryProvided {
						switch change := req.SalaryFrom.GetChange().(type) {
						case *pb.SalaryUpdate_Clear:
							if !tt.salaryNil {
								t.Error("unexpected salary clear")
							}
						case *pb.SalaryUpdate_Value:
							if tt.salaryNil || change.Value != 35000 {
								t.Errorf("unexpected salary value: %v", change.Value)
							}
						default:
							t.Error("missing salary change")
						}
					}
					return &pb.UpdateVacancyResponse{Vacancy: &pb.Vacancy{Id: 7, Title: "Updated"}}, tt.ucErr
				}
			}
			rec := httptest.NewRecorder()
			h.UpdateVacancy(rec, req)
			if rec.Code != tt.wantStatus {
				t.Fatalf("want %d, got %d: %s", tt.wantStatus, rec.Code, rec.Body.String())
			}
		})
	}
}

func TestMoreVacancyHandler_Delete(t *testing.T) {
	tests := []struct {
		name       string
		authorized bool
		id         string
		err        error
		status     int
		call       bool
	}{
		{"unauthorized", false, "7", nil, http.StatusUnauthorized, false},
		{"invalid ID", true, "abc", nil, http.StatusBadRequest, false},
		{"zero ID", true, "0", nil, http.StatusBadRequest, false},
		{"success", true, "7", nil, http.StatusNoContent, true},
		{"forbidden", true, "7", status.Error(codes.PermissionDenied, "forbidden"), http.StatusForbidden, true},
		{"not found", true, "7", status.Error(codes.NotFound, "not found"), http.StatusNotFound, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := &fakeVacancyClient{}
			h := vacancy.NewHandler(client)
			req := httptest.NewRequest(http.MethodDelete, "/api/vacancies/"+tt.id, nil)
			req.SetPathValue("id", tt.id)
			if tt.authorized {
				req = req.WithContext(auth.WithRole(auth.WithUserID(req.Context(), 12), models.RoleEmployer))
			}
			if tt.call {
				client.delete = func(ctx context.Context, req *pb.DeleteVacancyRequest) (*emptypb.Empty, error) {
					checkEmployerMetadata(t, ctx)
					if req.GetVacancyId() != 7 {
						t.Errorf("id = %d, want 7", req.GetVacancyId())
					}
					return &emptypb.Empty{}, tt.err
				}
			}
			rec := httptest.NewRecorder()
			h.Delete(rec, req)
			if rec.Code != tt.status {
				t.Fatalf("want %d, got %d: %s", tt.status, rec.Code, rec.Body.String())
			}
		})
	}
}
