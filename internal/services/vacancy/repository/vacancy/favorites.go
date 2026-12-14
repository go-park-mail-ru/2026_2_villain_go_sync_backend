package vacancy

import (
	"context"
	"errors"
	"fmt"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/apperrors"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/pagination"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/repository/structured"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const (
	favoriteVacancyFK = "favorite_vacancy_vacancy_fk"

	addFavoriteQuery = `
		INSERT INTO favorite_vacancy (user_id, vacancy_id)
		VALUES ($1, $2)
		ON CONFLICT (user_id, vacancy_id) DO NOTHING`

	removeFavoriteQuery = `
		DELETE FROM favorite_vacancy
		WHERE user_id = $1 AND vacancy_id = $2`

	isFavoriteQuery = `
		SELECT EXISTS (
		    SELECT 1 FROM favorite_vacancy
		    WHERE user_id = $1 AND vacancy_id = $2
		)`

	favoritesFrom = vacancyFrom + `
		JOIN favorite_vacancy AS f ON f.vacancy_id = v.vacancy_id
	` + latestVacancyVersion + `
		AND f.user_id = $1`

	countFavoritesQuery = `SELECT COUNT(*)` + favoritesFrom

	listFavoritesQuery = `SELECT ` + vacancyColumns + `, f.created_at` + favoritesFrom + `
		AND ($2::timestamptz IS NULL OR (f.created_at, f.vacancy_id) < ($2, $3::bigint))
		ORDER BY f.created_at DESC, f.vacancy_id DESC
		LIMIT $4`
)

func (r *PostgresRepository) AddFavorite(ctx context.Context, userID, vacancyID int64) error {
	_, err := r.pool.Exec(ctx, addFavoriteQuery, userID, vacancyID)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == foreignKeyViolationCode && pgErr.ConstraintName == favoriteVacancyFK {
			return apperrors.ErrNotFound
		}
		return fmt.Errorf("add favorite vacancy: %w", err)
	}
	return nil
}

func (r *PostgresRepository) RemoveFavorite(ctx context.Context, userID, vacancyID int64) error {
	if _, err := r.pool.Exec(ctx, removeFavoriteQuery, userID, vacancyID); err != nil {
		return fmt.Errorf("remove favorite vacancy: %w", err)
	}
	return nil
}

func (r *PostgresRepository) IsFavorite(ctx context.Context, userID, vacancyID int64) (bool, error) {
	var exists bool
	if err := r.pool.QueryRow(ctx, isFavoriteQuery, userID, vacancyID).Scan(&exists); err != nil {
		return false, fmt.Errorf("check favorite vacancy: %w", err)
	}
	return exists, nil
}

func (r *PostgresRepository) ListFavorites(ctx context.Context, userID int64, params pagination.Params) ([]models.FavoriteVacancy, int64, error) {
	var cursorTime, cursorID any
	if params.Cursor != nil {
		cursorTime, cursorID = params.Cursor.CreatedAt, params.Cursor.ID
	}

	favorites := make([]models.FavoriteVacancy, 0)
	var total int64
	err := structured.ReadTransaction(ctx, r.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, countFavoritesQuery, userID).Scan(&total); err != nil {
			return fmt.Errorf("count favorite vacancies: %w", err)
		}

		rows, err := tx.Query(ctx, listFavoritesQuery, userID, cursorTime, cursorID, params.Limit)
		if err != nil {
			return fmt.Errorf("list favorite vacancies: %w", err)
		}
		defer rows.Close()

		for rows.Next() {
			var favorite models.FavoriteVacancy
			favorite.Vacancy, err = scanVacancy(rows, &favorite.FavoritedAt)
			if err != nil {
				return fmt.Errorf("scan favorite vacancy: %w", err)
			}
			favorites = append(favorites, favorite)
		}
		if err := rows.Err(); err != nil {
			return fmt.Errorf("list favorite vacancies: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, 0, err
	}
	return favorites, total, nil
}
