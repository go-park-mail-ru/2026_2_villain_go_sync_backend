package application

import (
	"context"
	"time"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/apperrors"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"github.com/jackc/pgx/v5"
)

func (r *PostgresRepository) Indicators(ctx context.Context, userID int64, role models.Role) (models.ApplicationIndicators, error) {
	var result models.ApplicationIndicators
	err := r.pool.QueryRow(ctx, `
 SELECT
   CASE WHEN $2 = 'seeker' THEN (
     SELECT count(*) FROM application a
     JOIN application_status_history h ON h.application_id = a.application_id
     WHERE a.seeker_id = $1 AND h.seen_at IS NULL AND h.status <> 'created'
       AND h.status IS DISTINCT FROM (
          SELECT prev.status FROM application_status_history prev
          WHERE prev.application_id = h.application_id
            AND (prev.changed_at, prev.status_history_id) < (h.changed_at, h.status_history_id)
          ORDER BY prev.changed_at DESC, prev.status_history_id DESC LIMIT 1
       )
   ) ELSE 0 END,
   CASE WHEN $2 = 'employer' THEN (
     SELECT count(*) FROM vacancy v
     JOIN application a ON a.vacancy_id = v.vacancy_id
     JOIN application_status_history h ON h.application_id = a.application_id
     WHERE v.employer_id = $1 AND h.status = 'created' AND h.seen_at IS NULL
   ) ELSE 0 END`, userID, role).Scan(&result.UnseenApplicationUpdatesCount, &result.NewApplicationsCount)
	return result, err
}

func (r *PostgresRepository) MarkApplicationSeen(ctx context.Context, userID int64, role models.Role, id int64, through *time.Time) error {
	var found bool
	err := r.pool.QueryRow(ctx, `
 WITH owned AS (
   SELECT a.application_id FROM application a
   JOIN vacancy v ON v.vacancy_id = a.vacancy_id
   WHERE a.application_id = $1 AND (
     ($2 = 'seeker' AND a.seeker_id = $3) OR ($2 = 'employer' AND v.employer_id = $3)
   )
 ), marked AS (
   UPDATE application_status_history h SET seen_at = statement_timestamp()
   FROM owned WHERE h.application_id = owned.application_id AND h.seen_at IS NULL
     AND (h.status = 'created') = ($2 = 'employer')
     AND ($4::timestamptz IS NULL OR h.changed_at <= $4)
 )
 SELECT EXISTS (SELECT 1 FROM owned)`, id, role, userID, through).Scan(&found)
	if err == nil && !found {
		return apperrors.ErrNotFound
	}
	return err
}

func (r *PostgresRepository) PendingEvents(ctx context.Context, limit int) ([]models.ApplicationEvent, error) {
	rows, err := r.pool.Query(ctx, `
 SELECT o.event_id,o.recipient_id,o.code,o.vacancy_title,a.application_id,a.vacancy_id,o.occurred_at
 FROM application_event_outbox o
 LEFT JOIN application_status_history h ON h.status_history_id=o.status_history_id
 LEFT JOIN application a ON a.application_id=h.application_id
 ORDER BY o.event_id LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[models.ApplicationEvent])
}

func (r *PostgresRepository) AcknowledgeEvent(ctx context.Context, id int64) error {
	_, err := r.pool.Exec(ctx, "DELETE FROM application_event_outbox WHERE event_id=$1", id)
	return err
}
