BEGIN;

LOCK TABLE application_event_outbox IN ACCESS EXCLUSIVE MODE;
DO $$
BEGIN
    IF EXISTS (SELECT FROM application_event_outbox) THEN
        RAISE EXCEPTION 'Drain application_event_outbox before rollback';
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'hirenoon_application') THEN
        GRANT SELECT, UPDATE (read_at, is_read, updated_at) ON notification TO hirenoon_application;
        GRANT SELECT ON notification_topic TO hirenoon_application;
    END IF;
END;
$$;

DROP TRIGGER notification_changed ON notification;
DROP FUNCTION signal_notification();
CREATE OR REPLACE FUNCTION enqueue_notification(recipient BIGINT, event_code TEXT, vacancy_title TEXT, event_id BIGINT)
RETURNS VOID LANGUAGE plpgsql
SET search_path = pg_catalog, public, pg_temp
AS $$
DECLARE
    topic notification_topic%ROWTYPE;
BEGIN
    SELECT * INTO STRICT topic FROM notification_topic WHERE code = event_code;
    PERFORM pg_advisory_xact_lock(hashtextextended('notification:' || recipient, 0));
    INSERT INTO notification (user_id, topic_id, rendered_text, status_history_id, created_at)
    VALUES (recipient, topic.topic_id, replace(topic.body_template, '{vacancy}', vacancy_title), event_id, clock_timestamp())
    ON CONFLICT (status_history_id, topic_id) DO NOTHING;
    PERFORM pg_notify('hirenoon_notifications', recipient::text);
END;
$$;

CREATE TRIGGER application_view_notification AFTER UPDATE OF seen_at ON application_status_history
FOR EACH ROW WHEN (NEW.status = 'created' AND OLD.seen_at IS NULL AND NEW.seen_at IS NOT NULL)
EXECUTE FUNCTION notify_application_event();

DROP TABLE application_event_outbox;
ALTER TABLE notification DROP COLUMN event_id, DROP COLUMN dismissed_at, DROP COLUMN application_id, DROP COLUMN vacancy_id;

COMMIT;
