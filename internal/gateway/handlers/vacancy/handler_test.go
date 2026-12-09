package vacancy_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	pb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/vacancy/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/pagination"
	vacancydto "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/vacancy"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/handlers/vacancy"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestListVacancies_Success(t *testing.T) {
	stamp := time.Date(2026, 11, 21, 10, 0, 0, 123456000, time.UTC)
	items := []*pb.Vacancy{{Id: 1}, {Id: 2}}
	position := func(id int64) *pagination.Cursor {
		return &pagination.Cursor{CreatedAt: stamp, ID: id}
	}
	for _, tc := range []struct {
		name   string
		query  string
		cursor *pagination.Cursor
		limit  int
		items  []*pb.Vacancy
		ids    []int64
		next   *pagination.Cursor
	}{
		{name: "defaults", limit: 12, items: items, ids: []int64{1, 2}},
		{name: "first batch", query: "?limit=1", limit: 1, items: items[:1], ids: []int64{1}, next: position(1)},
		{name: "last batch", query: "?limit=1", cursor: position(1), limit: 1, items: items[1:], ids: []int64{2}},
		{name: "empty batch", query: "?limit=1", cursor: position(2), limit: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			token := func(cursor *pagination.Cursor) *string {
				if cursor == nil {
					return nil
				}
				raw, err := json.Marshal(cursor)
				if err != nil {
					t.Fatal(err)
				}
				str := base64.RawURLEncoding.EncodeToString(raw)
				return &str
			}
			cursor := token(tc.cursor)
			client := &fakeVacancyClient{list: func(_ context.Context, req *pb.ListVacanciesRequest) (*pb.ListVacanciesResponse, error) {
				if req.GetLimit() != int32(tc.limit) || (req.Cursor == nil) != (cursor == nil) || (cursor != nil && req.GetCursor() != *cursor) {
					t.Errorf("unexpected pagination request: %v", req)
				}
				return &pb.ListVacanciesResponse{Items: tc.items, Pagination: &pb.Pagination{
					Limit: int32(tc.limit), Total: 2, NextCursor: token(tc.next),
				}}, nil
			}}
			url := "/api/vacancies" + tc.query
			if cursor != nil {
				url += "&cursor=" + *cursor
			}
			req := httptest.NewRequest(http.MethodGet, url, nil)
			rec := httptest.NewRecorder()
			vacancy.NewHandler(client).ListVacancies(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
			}
			var response struct {
				Data pagination.Response[vacancydto.VacancyResponse] `json:"data"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
			actual := response.Data.Pagination
			want := pagination.Metadata{Limit: tc.limit, Total: 2}
			if tc.next != nil {
				if actual.NextCursor == nil {
					t.Fatal("missing next_cursor")
				}
				raw, err := base64.RawURLEncoding.DecodeString(*actual.NextCursor)
				if err != nil {
					t.Fatal(err)
				}
				var next pagination.Cursor
				if err := json.Unmarshal(raw, &next); err != nil || next != *tc.next {
					t.Fatalf("cursor = %+v, want %+v, err = %v", next, *tc.next, err)
				}
				want.NextCursor = actual.NextCursor
			}
			if actual != want {
				t.Errorf("pagination = %+v, want %+v", actual, want)
			}
			got := response.Data.Items
			if got == nil || len(got) != len(tc.ids) {
				t.Fatalf("unexpected items: %+v", got)
			}
			for i, item := range got {
				if item.ID != tc.ids[i] {
					t.Errorf("item %d ID = %d, want %d", i, item.ID, tc.ids[i])
				}
			}
		})
	}
}

func TestListVacancies_InvalidPagination(t *testing.T) {
	for _, query := range []string{"page=2", "cursor=", "cursor=%25", "cursor=e30", "cursor=e30&cursor=e30", "limit=", "limit=0", "limit=101"} {
		t.Run(query, func(t *testing.T) {
			client := &fakeVacancyClient{}
			req := httptest.NewRequest(http.MethodGet, "/api/vacancies?"+query, nil)
			rec := httptest.NewRecorder()
			vacancy.NewHandler(client).ListVacancies(rec, req)
			if rec.Code != http.StatusBadRequest {
				t.Errorf("expected 400, got %d: %s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestListVacancies_Filters(t *testing.T) {
	client := &fakeVacancyClient{list: func(_ context.Context, req *pb.ListVacanciesRequest) (*pb.ListVacanciesResponse, error) {
		if req.GetQuery() != "Go" || !slices.Equal(req.GetCategoryNames(), []string{"ИТ"}) ||
			req.GetEmployerId() != 7 || req.GetSalaryFrom() != 100000 || req.GetSalaryTo() != 150000 {
			t.Fatalf("unexpected legacy filter mapping: %v", req)
		}
		return &pb.ListVacanciesResponse{Pagination: &pb.Pagination{Limit: 6}}, nil
	}}
	url := "/api/vacancies?limit=6&query=+Go+&category=ИТ&city=Казань&employer_id=7" +
		"&work_format=remote&work_format=hybrid&employment_type=full&work_schedule=5_2&experience_level=1_3&from=100000&to=150000"
	req := httptest.NewRequest(http.MethodGet, url, nil)
	rec := httptest.NewRecorder()
	vacancy.NewHandler(client).ListVacancies(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestListVacancies_Error(t *testing.T) {
	client := &fakeVacancyClient{list: func(_ context.Context, req *pb.ListVacanciesRequest) (*pb.ListVacanciesResponse, error) {
		if req.GetLimit() != 12 {
			t.Errorf("limit = %d, want 12", req.GetLimit())
		}
		return nil, status.Error(codes.Internal, "db error")
	}}
	h := vacancy.NewHandler(client)

	req := httptest.NewRequest(http.MethodGet, "/api/vacancies", nil)
	rec := httptest.NewRecorder()
	h.ListVacancies(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("expected 500, got %d", rec.Code)
	}
}
func TestListVacanciesHTTPFilters(t *testing.T) {
	h := vacancy.NewHandler(&fakeVacancyClient{list: func(_ context.Context, req *pb.ListVacanciesRequest) (*pb.ListVacanciesResponse, error) {
		if !slices.Equal(req.GetCategoryIds(), []int64{1, 2}) || !slices.Equal(req.GetWorkFormats(), []string{"hybrid", "remote"}) ||
			!slices.Equal(req.GetCities(), []string{"Moscow", "Saint Petersburg"}) ||
			req.SalaryFrom == nil || req.GetSalaryFrom() != 1000 || req.GetCurrency() != "EUR" {
			t.Errorf("wrong filters: %v", req)
		}
		return &pb.ListVacanciesResponse{Pagination: &pb.Pagination{Limit: 12}}, nil
	}})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet,
		"/api/vacancies?category_id=1&category_id=2&work_format=hybrid&work_format=remote&city=Moscow&city=Saint+Petersburg&salary_from=1000&currency=EUR", nil)
	h.ListVacancies(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	for _, invalid := range []string{"category_id=0", "employer_id=abc", "salary_from=abc", "salary_to=abc", "from=abc", "to=abc"} {
		rec = httptest.NewRecorder()
		h.ListVacancies(rec, httptest.NewRequest(http.MethodGet, "/api/vacancies?"+invalid, nil))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status = %d, body = %s", invalid, rec.Code, rec.Body)
		}
	}
}
