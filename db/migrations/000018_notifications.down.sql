BEGIN;

DROP TRIGGER vacancy_removal_notification ON vacancy;
DROP TRIGGER application_view_notification ON application_status_history;
DROP TRIGGER application_status_notification ON application_status_history;
DROP FUNCTION notify_vacancy_removal(), notify_application_event();
DROP FUNCTION enqueue_notification(BIGINT, TEXT, TEXT, BIGINT);

DROP INDEX vacancy_by_employer, application_by_seeker, application_history_order,
           notification_unread, notification_recipient_stream, notification_recipient_page;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'hirenoon_application') THEN
        REVOKE SELECT, UPDATE (is_read, updated_at) ON notification FROM hirenoon_application;
        REVOKE SELECT ON notification_topic FROM hirenoon_application;
    END IF;
END;
$$;

ALTER TABLE application_status_history DROP COLUMN seen_at;
ALTER TABLE notification DROP COLUMN status_history_id, DROP COLUMN read_at;

DELETE FROM notification_topic t
WHERE code IN ('application_created', 'application_viewed', 'application_interview',
               'application_offer', 'application_rejected', 'vacancy_unavailable')
  AND NOT EXISTS (SELECT 1 FROM notification n WHERE n.topic_id = t.topic_id);

COMMIT;
