package vacancy

import (
	"context"

	vacancyv1 "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/vacancy/v1"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func (h *Handler) AddFavorite(ctx context.Context, req *vacancyv1.AddFavoriteRequest) (*emptypb.Empty, error) {
	userID, role, err := vacancyIdentity(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.usecase.AddFavorite(ctx, userID, role, req.GetVacancyId()); err != nil {
		return nil, vacancyRPCError(err)
	}
	return &emptypb.Empty{}, nil
}

func (h *Handler) RemoveFavorite(ctx context.Context, req *vacancyv1.RemoveFavoriteRequest) (*emptypb.Empty, error) {
	userID, role, err := vacancyIdentity(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.usecase.RemoveFavorite(ctx, userID, role, req.GetVacancyId()); err != nil {
		return nil, vacancyRPCError(err)
	}
	return &emptypb.Empty{}, nil
}

func (h *Handler) ListFavorites(ctx context.Context, req *vacancyv1.ListFavoritesRequest) (*vacancyv1.ListFavoritesResponse, error) {
	userID, role, err := vacancyIdentity(ctx)
	if err != nil {
		return nil, err
	}
	if req == nil {
		req = &vacancyv1.ListFavoritesRequest{}
	}
	params, err := vacancyPageParamsFromOptional(req.Limit, req.Cursor)
	if err != nil {
		return nil, err
	}
	page, err := h.usecase.ListFavorites(ctx, userID, role, params)
	if err != nil {
		return nil, vacancyRPCError(err)
	}
	items := make([]*vacancyv1.FavoriteVacancy, len(page.Items))
	for i, item := range page.Items {
		items[i] = &vacancyv1.FavoriteVacancy{
			Vacancy: toProtoVacancy(item.Vacancy), FavoritedAt: timestamppb.New(item.FavoritedAt),
			Note: item.Note,
		}
	}
	return &vacancyv1.ListFavoritesResponse{Items: items, Pagination: toProtoPagination(page.Pagination)}, nil
}

func (h *Handler) UpsertNote(ctx context.Context, req *vacancyv1.UpsertNoteRequest) (*emptypb.Empty, error) {
	userID, role, err := vacancyIdentity(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.usecase.UpsertNote(ctx, userID, role, req.GetVacancyId(), req.GetBody()); err != nil {
		return nil, vacancyRPCError(err)
	}
	return &emptypb.Empty{}, nil
}

func (h *Handler) DeleteNote(ctx context.Context, req *vacancyv1.DeleteNoteRequest) (*emptypb.Empty, error) {
	userID, role, err := vacancyIdentity(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.usecase.DeleteNote(ctx, userID, role, req.GetVacancyId()); err != nil {
		return nil, vacancyRPCError(err)
	}
	return &emptypb.Empty{}, nil
}
