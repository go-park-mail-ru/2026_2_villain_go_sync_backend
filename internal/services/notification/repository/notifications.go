package notification

import (
	"context"
	"time"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/apperrors"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/pagination"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/repository/structured"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type PgxPool interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	QueryRow(context.Context, string, ...any) pgx.Row
	BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error)
}

type PostgresRepository struct {
	pool PgxPool
}

func NewPostgresRepository(pool PgxPool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

const notificationSelect = `
 SELECT n.notification_id, n.user_id, t.code, t.title, n.rendered_text,
        n.created_at, n.read_at, n.application_id, n.vacancy_id
 FROM notification n
 JOIN notification_topic t ON t.topic_id = n.topic_id
 WHERE n.user_id = $1 AND n.dismissed_at IS NULL`

const unreadCount = `SELECT count(*) FROM notification WHERE user_id = $1 AND dismissed_at IS NULL AND read_at IS NULL`

func notifications(rows pgx.Rows, err error) ([]models.Notification, error) {
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[models.Notification])
}

func (r *PostgresRepository) ListNotifications(ctx context.Context, userID int64, params pagination.Params) ([]models.Notification, int64, int64, error) {
	var items []models.Notification
	var total, readThrough int64
	var at *time.Time
	var id int64
	if params.Cursor != nil {
		at, id = &params.Cursor.CreatedAt, params.Cursor.ID
	}
	err := structured.ReadTransaction(ctx, r.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT count(*), COALESCE(max(notification_id), 0) FROM notification WHERE user_id = $1 AND dismissed_at IS NULL`, userID).Scan(&total, &readThrough); err != nil {
			return err
		}
		var err error
		items, err = notifications(tx.Query(ctx, notificationSelect+`
    AND ($2::timestamptz IS NULL OR (n.created_at, n.notification_id) < ($2, $3))
    ORDER BY n.created_at DESC, n.notification_id DESC LIMIT $4`, userID, at, id, params.Limit))
		return err
	})
	return items, total, readThrough, err
}

func (r *PostgresRepository) UnreadCount(ctx context.Context, userID int64) (int64, error) {
	var count int64
	err := r.pool.QueryRow(ctx, unreadCount, userID).Scan(&count)
	return count, err
}

const readNotifications = `
 UPDATE notification SET read_at = statement_timestamp(), updated_at = statement_timestamp(), is_read = TRUE
 WHERE user_id = $1 AND dismissed_at IS NULL AND read_at IS NULL`

func (r *PostgresRepository) MarkRead(ctx context.Context, userID, id int64) error {
	var found bool
	err := r.pool.QueryRow(ctx, `WITH marked AS (`+readNotifications+` AND notification_id = $2)
 SELECT EXISTS (SELECT 1 FROM notification WHERE user_id = $1 AND dismissed_at IS NULL AND notification_id = $2)`, userID, id).Scan(&found)
	if err == nil && !found {
		return apperrors.ErrNotFound
	}
	return err
}

func (r *PostgresRepository) StreamStart(ctx context.Context, userID int64) (int64, time.Time, error) {
	var id int64
	var at time.Time
	err := r.pool.QueryRow(ctx, `SELECT COALESCE(max(notification_id), 0), statement_timestamp() FROM notification WHERE user_id = $1`, userID).Scan(&id, &at)
	return id, at, err
}

func (r *PostgresRepository) NotificationsAfter(ctx context.Context, userID, id int64, limit int) ([]models.Notification, error) {
	return notifications(r.pool.Query(ctx, notificationSelect+`
 AND n.notification_id > $2 ORDER BY n.notification_id LIMIT $3`, userID, id, limit))
}

func (r *PostgresRepository) MarkAllRead(ctx context.Context, userID int64, through *int64) (time.Time, error) {
	var at time.Time
	err := r.pool.QueryRow(ctx, `WITH marked AS (`+readNotifications+` AND ($2::bigint IS NULL OR notification_id <= $2))
 SELECT statement_timestamp()`, userID, through).Scan(&at)
	return at, err
}

func (r *PostgresRepository) Dismiss(ctx context.Context, userID, id int64) error {
	var found bool
	err := r.pool.QueryRow(ctx, `WITH hidden AS (
 UPDATE notification SET dismissed_at=statement_timestamp(), updated_at=statement_timestamp()
 WHERE user_id=$1 AND notification_id=$2 AND dismissed_at IS NULL)
 SELECT EXISTS (SELECT 1 FROM notification WHERE user_id=$1 AND notification_id=$2)`, userID, id).Scan(&found)
	if err == nil && !found {
		return apperrors.ErrNotFound
	}
	return err
}

func (r *PostgresRepository) Publish(ctx context.Context, event models.ApplicationEvent) error {
	_, err := r.pool.Exec(ctx, `
 WITH locked AS MATERIALIZED (SELECT pg_advisory_xact_lock(hashtextextended('notification:' || $1::bigint, 0)))
 INSERT INTO notification(user_id,topic_id,rendered_text,event_id,application_id,vacancy_id,created_at)
 SELECT $1,t.topic_id,replace(t.body_template,'{vacancy}',$3),$4,$5,$6,$7
 FROM locked LEFT JOIN notification_topic t ON t.code=$2
 ON CONFLICT(event_id) DO NOTHING`, event.RecipientID, event.Code, event.VacancyTitle, event.ID, event.ApplicationID, event.VacancyID, event.OccurredAt)
	return err
}
