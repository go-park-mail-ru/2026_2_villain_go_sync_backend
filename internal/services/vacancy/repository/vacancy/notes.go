package vacancy

import (
	"context"
	"fmt"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/apperrors"
)

const (
	upsertNoteQuery = `
		INSERT INTO vacancy_note (user_id, vacancy_id, body)
		SELECT user_id, vacancy_id, $3 FROM favorite_vacancy
		WHERE user_id = $1 AND vacancy_id = $2
		FOR KEY SHARE
		ON CONFLICT (user_id, vacancy_id) DO UPDATE
		SET body = EXCLUDED.body, updated_at = NOW()`

	deleteNoteQuery = `
		DELETE FROM vacancy_note
		WHERE user_id = $1 AND vacancy_id = $2`
)

func (r *PostgresRepository) UpsertNote(ctx context.Context, userID, vacancyID int64, body string) error {
	result, err := r.pool.Exec(ctx, upsertNoteQuery, userID, vacancyID, body)
	if err != nil {
		return fmt.Errorf("upsert vacancy note: %w", err)
	}
	if result.RowsAffected() == 0 {
		return apperrors.ErrNotFound
	}
	return nil
}

func (r *PostgresRepository) DeleteNote(ctx context.Context, userID, vacancyID int64) error {
	if _, err := r.pool.Exec(ctx, deleteNoteQuery, userID, vacancyID); err != nil {
		return fmt.Errorf("delete vacancy note: %w", err)
	}
	return nil
}
