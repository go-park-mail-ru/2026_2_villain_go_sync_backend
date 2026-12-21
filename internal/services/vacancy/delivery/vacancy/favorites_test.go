package vacancy

import (
	"context"
	"net"
	"strconv"
	"testing"
	"time"

	pb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/vacancy/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/apperrors"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/pagination"
	usecase "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/vacancy/usecase/vacancy"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/rpcidentity"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/proto"
)

func TestFavoritesOverGRPC(t *testing.T) {
	const (
		userID    int64 = 12
		vacancyID int64 = 7
		limit           = 1
	)
	repo := usecase.NewMockVacancyRepository(gomock.NewController(t))
	listener := bufconn.Listen(1 << 20)
	server := grpc.NewServer()
	pb.RegisterVacancyServiceServer(server, NewHandler(usecase.NewVacancyUsecase(repo, nil, nil)))
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)

	conn, err := grpc.NewClient("passthrough:///vacancy", grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return listener.DialContext(ctx) }))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	client := pb.NewVacancyServiceClient(conn)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	user := strconv.FormatInt(userID, 10)
	seeker := metadata.AppendToOutgoingContext(ctx, rpcidentity.UserIDKey, user, rpcidentity.RoleKey, string(models.RoleSeeker))
	employer := metadata.AppendToOutgoingContext(ctx, rpcidentity.UserIDKey, user, rpcidentity.RoleKey, string(models.RoleEmployer))
	duplicate := metadata.AppendToOutgoingContext(seeker, rpcidentity.UserIDKey, user)

	checkCode := func(err error, want codes.Code) {
		t.Helper()
		if status.Code(err) != want {
			t.Fatalf("error = %v, want %s", err, want)
		}
	}
	add := &pb.AddFavoriteRequest{VacancyId: vacancyID}
	remove := &pb.RemoveFavoriteRequest{VacancyId: vacancyID}
	upsert := &pb.UpsertNoteRequest{VacancyId: vacancyID, Body: "test"}
	removeNote := &pb.DeleteNoteRequest{VacancyId: vacancyID}
	list := &pb.ListFavoritesRequest{Limit: proto.Int32(limit)}
	for _, identity := range []struct {
		ctx  context.Context
		code codes.Code
	}{
		{ctx, codes.Unauthenticated},
		{duplicate, codes.Unauthenticated},
		{employer, codes.PermissionDenied},
	} {
		_, err := client.AddFavorite(identity.ctx, add)
		checkCode(err, identity.code)
		_, err = client.RemoveFavorite(identity.ctx, remove)
		checkCode(err, identity.code)
		_, err = client.UpsertNote(identity.ctx, upsert)
		checkCode(err, identity.code)
		_, err = client.DeleteNote(identity.ctx, removeNote)
		checkCode(err, identity.code)
		_, err = client.ListFavorites(identity.ctx, list)
		checkCode(err, identity.code)
	}

	_, err = client.AddFavorite(seeker, &pb.AddFavoriteRequest{})
	checkCode(err, codes.InvalidArgument)
	_, err = client.ListFavorites(seeker, &pb.ListFavoritesRequest{Cursor: proto.String("!")})
	checkCode(err, codes.InvalidArgument)

	repo.EXPECT().AddFavorite(gomock.Any(), userID, vacancyID).Return(apperrors.ErrNotFound)
	_, err = client.AddFavorite(seeker, add)
	checkCode(err, codes.NotFound)

	repo.EXPECT().AddFavorite(gomock.Any(), userID, vacancyID).Return(nil).Times(2)
	for range 2 {
		response, err := client.AddFavorite(seeker, add)
		checkCode(err, codes.OK)
		if response == nil {
			t.Fatal("expected Empty response")
		}
	}

	_, err = client.UpsertNote(seeker, &pb.UpsertNoteRequest{VacancyId: vacancyID, Body: " "})
	checkCode(err, codes.InvalidArgument)
	repo.EXPECT().UpsertNote(gomock.Any(), userID, vacancyID, upsert.Body).Return(apperrors.ErrNotFound)
	_, err = client.UpsertNote(seeker, upsert)
	checkCode(err, codes.NotFound)
	repo.EXPECT().UpsertNote(gomock.Any(), userID, vacancyID, upsert.Body).Return(nil)
	_, err = client.UpsertNote(seeker, upsert)
	checkCode(err, codes.OK)
	repo.EXPECT().DeleteNote(gomock.Any(), userID, vacancyID).Return(nil)
	_, err = client.DeleteNote(seeker, removeNote)
	checkCode(err, codes.OK)

	stamp := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	items := []models.FavoriteVacancy{
		{Note: &upsert.Body, Vacancy: models.Vacancy{ID: vacancyID, Title: "Go", CreatedAt: stamp.Add(-time.Hour)}, FavoritedAt: stamp},
		{Vacancy: models.Vacancy{ID: 4, CreatedAt: stamp.Add(-2 * time.Hour)}, FavoritedAt: stamp},
	}
	params := pagination.Params{Limit: limit + 1, Sort: pagination.SortNewest}
	repo.EXPECT().ListFavorites(gomock.Any(), userID, params).Return(items, int64(len(items)), nil)
	first, err := client.ListFavorites(seeker, list)
	if err != nil || len(first.GetItems()) != limit || first.GetPagination().GetLimit() != limit ||
		first.GetPagination().GetTotal() != int64(len(items)) || first.GetPagination().NextCursor == nil {
		t.Fatalf("first page = %v, err = %v", first, err)
	}
	item := first.GetItems()[0]
	if item.GetNote() != upsert.Body || item.GetVacancy().GetId() != vacancyID || item.GetVacancy().GetTitle() != "Go" ||
		!item.GetFavoritedAt().AsTime().Equal(stamp) || !item.GetVacancy().GetCreatedAt().AsTime().Equal(items[0].Vacancy.CreatedAt) {
		t.Fatalf("unexpected favorite: %v", item)
	}

	params.Cursor = &pagination.Cursor{Sort: pagination.SortNewest, CreatedAt: stamp, ID: vacancyID}
	repo.EXPECT().ListFavorites(gomock.Any(), userID, params).Return(items[limit:], int64(len(items)), nil)
	last, err := client.ListFavorites(seeker, &pb.ListFavoritesRequest{Limit: list.Limit, Cursor: first.GetPagination().NextCursor})
	if err != nil || len(last.GetItems()) != limit || last.GetItems()[0].Note != nil || last.GetItems()[0].GetVacancy().GetId() != items[limit].Vacancy.ID ||
		last.GetPagination().GetTotal() != int64(len(items)) || last.GetPagination().NextCursor != nil {
		t.Fatalf("last page = %v, err = %v", last, err)
	}

	repo.EXPECT().RemoveFavorite(gomock.Any(), userID, vacancyID).Return(nil).Times(2)
	for range 2 {
		response, err := client.RemoveFavorite(seeker, remove)
		checkCode(err, codes.OK)
		if response == nil {
			t.Fatal("expected Empty response")
		}
	}
}
