package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	pb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/vacancy/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/pagination"
	dto "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/vacancy"
	tokens "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/auth/security"
	delivery "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/vacancy/delivery/vacancy"
	usecase "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/vacancy/usecase/vacancy"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/rpcidentity"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestGatewayVacancyFavoriteProjection(t *testing.T) {
	const (
		vacancyID int64 = 7
		seekerID  int64 = 42
		otherID   int64 = 43
		catalog         = "/api/vacancies?limit=1&query=Go&user_id=42"
		detail          = "/api/vacancies/7?user_id=42"
		favorite        = "/api/favorites/vacancies/7"
	)
	manager, cfg := testConfig(t)
	repo := usecase.NewMockVacancyRepository(gomock.NewController(t))
	handler := delivery.NewHandler(usecase.NewVacancyUsecase(repo, nil, nil))
	gw := testGateway(t, cfg, func(ctx context.Context, req any, _ *grpc.UnaryServerInfo, _ grpc.UnaryHandler) (any, error) {
		switch request := req.(type) {
		case *pb.GetVacancyRequest:
			return handler.GetVacancy(ctx, request)
		case *pb.ListVacanciesRequest:
			return handler.ListVacancies(ctx, request)
		case *pb.AddFavoriteRequest:
			return handler.AddFavorite(ctx, request)
		case *pb.RemoveFavoriteRequest:
			return handler.RemoveFavorite(ctx, request)
		default:
			t.Errorf("unexpected RPC request: %T", req)
			return nil, status.Error(codes.Unimplemented, "unexpected call")
		}
	})
	token := func(id int64, role models.Role) string {
		t.Helper()
		value, err := manager.Generate(id, role, tokens.TokenTypeAccess)
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	seeker := token(seekerID, models.RoleSeeker)
	other := token(otherID, models.RoleSeeker)
	employer := token(seekerID, models.RoleEmployer)
	request := func(method, path, cookie string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set(rpcidentity.UserIDKey, "42")
		req.Header.Set(rpcidentity.RoleKey, string(models.RoleSeeker))
		if cookie != "" {
			req.AddCookie(&http.Cookie{Name: "access_token", Value: cookie})
		}
		req.AddCookie(&http.Cookie{Name: "csrf_token", Value: "csrf"})
		req.Header.Set("X-CSRF-Token", "csrf")
		rec := httptest.NewRecorder()
		gw.Handler.ServeHTTP(rec, req)
		return rec
	}
	assertRead := func(cookie string, viewer *int64, favorite bool) {
		t.Helper()
		vacancy := models.Vacancy{ID: vacancyID, Title: "Go", IsFavorite: favorite}
		repo.EXPECT().ListVacancies(gomock.Any(), pagination.Params{Limit: 2}, "Go", dto.CatalogFilters{}, viewer).
			Return([]models.Vacancy{vacancy}, int64(1), nil)
		repo.EXPECT().GetByID(gomock.Any(), vacancyID, viewer).Return(vacancy, nil)

		for _, path := range []string{catalog, detail} {
			rec := request(http.MethodGet, path, cookie)
			if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "private, no-store" ||
				!strings.Contains(strings.Join(rec.Header().Values("Vary"), ","), "Cookie") {
				t.Fatalf("%s: HTTP %d, headers = %v, body = %s", path, rec.Code, rec.Header(), rec.Body.String())
			}

			type card struct {
				ID       int64 `json:"id"`
				Favorite *bool `json:"is_favorite"`
			}
			var response struct {
				Data struct {
					card
					Items      []card              `json:"items"`
					Pagination pagination.Metadata `json:"pagination"`
				} `json:"data"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
			item := response.Data.card
			if path == catalog {
				if len(response.Data.Items) != 1 || response.Data.Pagination.Total != 1 || response.Data.Pagination.Limit != 1 {
					t.Fatalf("unexpected page: %s", rec.Body.String())
				}
				item = response.Data.Items[0]
			}
			if item.ID != vacancyID || item.Favorite == nil || *item.Favorite != favorite {
				t.Fatalf("%s: got %s, want vacancy %d with is_favorite=%t", path, rec.Body.String(), vacancyID, favorite)
			}
		}
	}

	ownerID, strangerID := seekerID, otherID
	assertRead(seeker, &ownerID, false)
	repo.EXPECT().AddFavorite(gomock.Any(), seekerID, vacancyID).Return(nil)
	if rec := request(http.MethodPut, favorite, seeker); rec.Code != http.StatusNoContent {
		t.Fatalf("add: HTTP %d, body = %s", rec.Code, rec.Body.String())
	}
	assertRead(seeker, &ownerID, true)
	assertRead(other, &strangerID, false)
	assertRead(employer, nil, false)
	assertRead("", nil, false)
	assertRead("invalid-token", nil, false)
	repo.EXPECT().RemoveFavorite(gomock.Any(), seekerID, vacancyID).Return(nil)
	if rec := request(http.MethodDelete, favorite, seeker); rec.Code != http.StatusNoContent {
		t.Fatalf("remove: HTTP %d, body = %s", rec.Code, rec.Body.String())
	}
	assertRead(seeker, &ownerID, false)
}
