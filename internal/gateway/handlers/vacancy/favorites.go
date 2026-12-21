package vacancy

import (
	"context"
	"net/http"

	pb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/vacancy/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/apperrors"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/pagination"
	dto "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/vacancy"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/httputil"
	authctx "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/security"
)

const emptyFavoritesResponse = "empty vacancy service response"

func (h *Handler) ListFavorites(w http.ResponseWriter, r *http.Request) {
	ctx, ok := favoriteIdentity(w, r)
	if !ok {
		return
	}
	params, ok := httputil.ReadPagination(w, r)
	if !ok {
		return
	}
	limit, cursor := vacancyListRequest(r, params.Limit)
	response, err := h.vacancy.ListFavorites(ctx, &pb.ListFavoritesRequest{Limit: limit, Cursor: cursor})
	if err != nil {
		writeVacancyGRPCError(w, err, "failed to list favorite vacancies")
		return
	}
	if response.GetPagination() == nil {
		httputil.WriteError(w, http.StatusInternalServerError, emptyFavoritesResponse)
		return
	}
	items := make([]dto.FavoriteVacancyResponse, 0, len(response.GetItems()))
	for _, item := range response.GetItems() {
		if item.GetVacancy() == nil || item.GetFavoritedAt() == nil {
			httputil.WriteError(w, http.StatusInternalServerError, emptyFavoritesResponse)
			return
		}
		items = append(items, dto.FavoriteVacancyResponse{
			VacancyWithFavoriteResponse: newVacancyWithFavorite(item.GetVacancy()),
			FavoritedAt:                 timestamp(item.GetFavoritedAt()),
			Note:                        item.Note,
		})
	}
	httputil.WriteOK(w, http.StatusOK, pagination.Response[dto.FavoriteVacancyResponse]{
		Items: items, Pagination: paginationMetadata(response.GetPagination()),
	})
}

func (h *Handler) AddFavorite(w http.ResponseWriter, r *http.Request) {
	ctx, id, ok := favoriteTarget(w, r)
	if !ok {
		return
	}
	if _, err := h.vacancy.AddFavorite(ctx, &pb.AddFavoriteRequest{VacancyId: id}); err != nil {
		writeVacancyGRPCError(w, err, "failed to add favorite vacancy")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) RemoveFavorite(w http.ResponseWriter, r *http.Request) {
	ctx, id, ok := favoriteTarget(w, r)
	if !ok {
		return
	}
	if _, err := h.vacancy.RemoveFavorite(ctx, &pb.RemoveFavoriteRequest{VacancyId: id}); err != nil {
		writeVacancyGRPCError(w, err, "failed to remove favorite vacancy")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func favoriteIdentity(w http.ResponseWriter, r *http.Request) (context.Context, bool) {
	w.Header().Set("Cache-Control", "private, no-store")
	ctx, ok := authctx.OutgoingIdentityContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return nil, false
	}
	role, _ := authctx.RoleFromContext(ctx)
	if !role.IsSeeker() {
		httputil.WriteError(w, http.StatusForbidden, apperrors.ErrForbidden.Error())
		return nil, false
	}
	return ctx, true
}

func favoriteTarget(w http.ResponseWriter, r *http.Request) (context.Context, int64, bool) {
	ctx, ok := favoriteIdentity(w, r)
	if !ok {
		return nil, 0, false
	}
	id, err := parseVacancyID(r)
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return nil, 0, false
	}
	return ctx, id, true
}

func (h *Handler) UpsertNote(w http.ResponseWriter, r *http.Request) {
	ctx, id, ok := favoriteTarget(w, r)
	if !ok {
		return
	}
	var request UpsertNoteRequest
	if !decodeVacancyJSON(w, r, &request) {
		return
	}
	if _, err := h.vacancy.UpsertNote(ctx, &pb.UpsertNoteRequest{VacancyId: id, Body: request.Body}); err != nil {
		writeVacancyGRPCError(w, err, "failed to save vacancy note")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) DeleteNote(w http.ResponseWriter, r *http.Request) {
	ctx, id, ok := favoriteTarget(w, r)
	if !ok {
		return
	}
	if _, err := h.vacancy.DeleteNote(ctx, &pb.DeleteNoteRequest{VacancyId: id}); err != nil {
		writeVacancyGRPCError(w, err, "failed to delete vacancy note")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
