package applicationhistory

import (
	"context"
	"fmt"
	"time"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"github.com/jackc/pgx/v5"
)

func Load(ctx context.Context, tx pgx.Tx, ids []int64) (map[int64][]models.ApplicationStatus, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `
		SELECT application_id, status, reason_code, comment, changed_at
		FROM application_status_history
		WHERE application_id = ANY($1::bigint[])
		ORDER BY application_id, changed_at, status_history_id`, ids)
	if err != nil {
		return nil, fmt.Errorf("load application history: %w", err)
	}
	defer rows.Close()
	histories := make(map[int64][]models.ApplicationStatus, len(ids))
	for rows.Next() {
		var id int64
		var event models.ApplicationStatus
		if err := rows.Scan(&id, &event.Value, &event.ReasonCode, &event.StatusComment, &event.StatusChangedAt); err != nil {
			return nil, fmt.Errorf("scan application history: %w", err)
		}
		histories[id] = append(histories[id], event)
	}
	return histories, rows.Err()
}

func WithInitial(history []models.ApplicationStatus, createdAt time.Time) []models.ApplicationStatus {
	for _, event := range history {
		if event.Value == models.ApplicationCreated {
			return history
		}
	}
	return append([]models.ApplicationStatus{{Value: models.ApplicationCreated, StatusChangedAt: createdAt}}, history...)
}
