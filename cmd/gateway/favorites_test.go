package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	pb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/vacancy/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/pagination"
	dto "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/vacancy"
	tokens "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/auth/security"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/rpcidentity"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestGatewayFavoriteVacancies(t *testing.T) {
	const (
		collection = "/api/favorites/vacancies"
		itemPath   = collection + "/7"
		notePath   = itemPath + "/note"
		userID     = 42
		vacancyID  = 7
		logo       = "/api/employers/9/logo"
	)
	manager, cfg := testConfig(t)
	stamp := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	cursorPage, err := pagination.NewPage([]int64{vacancyID, 4}, 1, 2, func(id int64) pagination.Cursor {
		return pagination.Cursor{ID: id, CreatedAt: stamp, Sort: pagination.SortNewest}
	})
	if err != nil {
		t.Fatal(err)
	}
	cursor := cursorPage.Pagination.NextCursor

	calls := make(chan any, 1)
	gw := testGateway(t, cfg, func(ctx context.Context, req any, _ *grpc.UnaryServerInfo, _ grpc.UnaryHandler) (any, error) {
		calls <- req
		if id, role, ok := rpcidentity.FromIncomingContext(ctx); !ok || id != userID || !role.IsSeeker() {
			t.Errorf("unexpected RPC identity: %d, %s, %t", id, role, ok)
		}
		switch request := req.(type) {
		case *pb.UpsertNoteRequest, *pb.DeleteNoteRequest:
			return &emptypb.Empty{}, nil
		case *pb.AddFavoriteRequest:
			if request.GetVacancyId() == 404 {
				return nil, status.Error(codes.NotFound, "vacancy not found")
			}
			return &emptypb.Empty{}, nil
		case *pb.RemoveFavoriteRequest:
			if request.GetVacancyId() == 504 {
				return nil, status.Error(codes.DeadlineExceeded, "timeout")
			}
			if request.GetVacancyId() == 503 {
				return nil, status.Error(codes.Unavailable, "unavailable")
			}
			return &emptypb.Empty{}, nil
		case *pb.ListFavoritesRequest:
			if request.GetLimit() == 2 {
				return &pb.ListFavoritesResponse{Items: []*pb.FavoriteVacancy{{Vacancy: &pb.Vacancy{Id: vacancyID}, FavoritedAt: timestamppb.New(stamp), Note: proto.String("текст")}}, Pagination: &pb.Pagination{Limit: request.GetLimit(), Total: 1}}, nil
			}
			if request.Cursor == nil {
				return &pb.ListFavoritesResponse{Pagination: &pb.Pagination{Limit: request.GetLimit()}}, nil
			}
			return &pb.ListFavoritesResponse{
				Items: []*pb.FavoriteVacancy{{
					Vacancy: &pb.Vacancy{Id: 4, Title: "Go", IsFavorite: true, CreatedAt: timestamppb.New(stamp.Add(-time.Hour)),
						Company: &pb.Vacancy_Company{LogoUrl: proto.String(logo)}},
					FavoritedAt: timestamppb.New(stamp),
				}},
				Pagination: &pb.Pagination{Limit: request.GetLimit(), Total: 2},
			}, nil
		default:
			return nil, status.Error(codes.Unimplemented, "unexpected call")
		}
	})

	seeker, err := manager.Generate(userID, models.RoleSeeker, tokens.TokenTypeAccess)
	if err != nil {
		t.Fatal(err)
	}
	employer, err := manager.Generate(userID, models.RoleEmployer, tokens.TokenTypeAccess)
	if err != nil {
		t.Fatal(err)
	}
	request := func(method, path, access string, csrf bool) *httptest.ResponseRecorder {
		payload := ""
		if method == http.MethodPut && path == notePath {
			payload = `{"body":"текст"}`
		}
		req := httptest.NewRequest(method, path, strings.NewReader(payload))
		req.Header.Set(rpcidentity.UserIDKey, "999")
		req.Header.Set(rpcidentity.RoleKey, string(models.RoleEmployer))
		if access != "" {
			req.AddCookie(&http.Cookie{Name: "access_token", Value: access})
		}
		if csrf {
			req.AddCookie(&http.Cookie{Name: "csrf_token", Value: "csrf"})
			req.Header.Set("X-CSRF-Token", "csrf")
		}
		rec := httptest.NewRecorder()
		gw.Handler.ServeHTTP(rec, req)
		return rec
	}

	for _, route := range []struct{ method, path string }{
		{http.MethodGet, collection},
		{http.MethodPut, notePath}, {http.MethodDelete, notePath},
		{http.MethodPut, itemPath}, {http.MethodDelete, itemPath},
	} {
		for _, identity := range []struct {
			token string
			want  int
		}{{"", http.StatusUnauthorized}, {employer, http.StatusForbidden}} {
			if got := request(route.method, route.path, identity.token, true).Code; got != identity.want {
				t.Fatalf("%s %s: got %d, want %d", route.method, route.path, got, identity.want)
			}
		}
	}

	for _, method := range []string{http.MethodPut, http.MethodDelete} {
		if got := request(method, notePath, seeker, false).Code; got != http.StatusForbidden {
			t.Fatalf("note without CSRF: %d", got)
		}
		if got := request(method, itemPath, seeker, false).Code; got != http.StatusForbidden {
			t.Fatalf("%s without CSRF: got %d", method, got)
		}
	}
	for _, method := range []string{http.MethodPut, http.MethodDelete} {
		if got := request(method, collection+"/0", seeker, true).Code; got != http.StatusBadRequest {
			t.Fatalf("%s with invalid ID: got %d", method, got)
		}
	}
	if got := request(http.MethodGet, collection+"?cursor=!", seeker, true).Code; got != http.StatusBadRequest {
		t.Fatalf("invalid cursor: got %d", got)
	}
	select {
	case call := <-calls:
		t.Fatalf("invalid requests reached gRPC: %v", call)
	default:
	}

	for _, tc := range []struct {
		method, path string
		want         int
		rpc          proto.Message
		body         string
	}{
		{http.MethodPut, notePath, http.StatusNoContent, &pb.UpsertNoteRequest{VacancyId: vacancyID, Body: "текст"}, ""},
		{http.MethodDelete, notePath, http.StatusNoContent, &pb.DeleteNoteRequest{VacancyId: vacancyID}, ""},
		{http.MethodPut, itemPath + "?user_id=999", http.StatusNoContent, &pb.AddFavoriteRequest{VacancyId: vacancyID}, ""},
		{http.MethodPut, itemPath, http.StatusNoContent, &pb.AddFavoriteRequest{VacancyId: vacancyID}, ""},
		{http.MethodDelete, itemPath, http.StatusNoContent, &pb.RemoveFavoriteRequest{VacancyId: vacancyID}, ""},
		{http.MethodDelete, itemPath, http.StatusNoContent, &pb.RemoveFavoriteRequest{VacancyId: vacancyID}, ""},
		{http.MethodPut, collection + "/404", http.StatusNotFound, &pb.AddFavoriteRequest{VacancyId: 404}, ""},
		{http.MethodDelete, collection + "/503", http.StatusServiceUnavailable, &pb.RemoveFavoriteRequest{VacancyId: 503}, ""},
		{http.MethodDelete, collection + "/504", http.StatusGatewayTimeout, &pb.RemoveFavoriteRequest{VacancyId: 504}, ""},
		{http.MethodGet, collection + "?limit=1", http.StatusOK, &pb.ListFavoritesRequest{Limit: proto.Int32(1)}, `"items":[]`},
		{http.MethodGet, collection + "?limit=2", http.StatusOK, &pb.ListFavoritesRequest{Limit: proto.Int32(2)}, `"note":"текст"`},
	} {
		rec := request(tc.method, tc.path, seeker, true)
		if rec.Code != tc.want || !strings.Contains(rec.Body.String(), tc.body) ||
			(tc.want == http.StatusNoContent && rec.Body.Len() != 0) {
			t.Fatalf("%s %s: got %d %q, want %d %q", tc.method, tc.path, rec.Code, rec.Body.String(), tc.want, tc.body)
		}
		select {
		case actual := <-calls:
			if got, ok := actual.(proto.Message); !ok || !proto.Equal(got, tc.rpc) {
				t.Fatalf("gRPC request = %v, want %v", actual, tc.rpc)
			}
		default:
			t.Fatal("expected gRPC request")
		}
	}

	rec := request(http.MethodGet, collection+"?limit=1&cursor="+url.QueryEscape(*cursor), seeker, true)
	var body struct {
		Data pagination.Response[dto.FavoriteVacancyResponse] `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); rec.Code != http.StatusOK || err != nil ||
		len(body.Data.Items) != 1 || body.Data.Pagination.Limit != 1 || body.Data.Pagination.Total != 2 || body.Data.Pagination.NextCursor != nil {
		t.Fatalf("page: HTTP %d %q, err = %v", rec.Code, rec.Body.String(), err)
	}
	item := body.Data.Items[0]
	if !strings.Contains(rec.Body.String(), `"note":null`) || !item.IsFavorite || item.ID != 4 || item.Title != "Go" || item.LogoURL == nil || *item.LogoURL != logo ||
		!item.FavoritedAt.Equal(stamp) || !item.CreatedAt.Equal(stamp.Add(-time.Hour)) {
		t.Fatalf("unexpected favorite card: %+v", item)
	}
	select {
	case actual := <-calls:
		if got, ok := actual.(*pb.ListFavoritesRequest); !ok || !proto.Equal(got, &pb.ListFavoritesRequest{Limit: proto.Int32(1), Cursor: cursor}) {
			t.Fatalf("pagination gRPC request = %v", actual)
		}
	default:
		t.Fatal("expected pagination gRPC request")
	}
}
