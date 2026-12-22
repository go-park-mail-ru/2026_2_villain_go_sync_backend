BEGIN;

ALTER TABLE notification
    ADD COLUMN event_id BIGINT UNIQUE,
    ADD COLUMN dismissed_at TIMESTAMPTZ,
    ADD COLUMN application_id BIGINT REFERENCES application (application_id) ON DELETE SET NULL,
    ADD COLUMN vacancy_id BIGINT REFERENCES vacancy (vacancy_id) ON DELETE SET NULL;

UPDATE notification n
SET application_id = h.application_id, vacancy_id = a.vacancy_id
FROM application_status_history h JOIN application a USING (application_id)
WHERE n.status_history_id = h.status_history_id;

CREATE TABLE application_event_outbox (
    event_id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    recipient_id BIGINT NOT NULL REFERENCES app_user (user_id) ON DELETE CASCADE,
    code TEXT NOT NULL,
    vacancy_title TEXT NOT NULL,
    status_history_id BIGINT REFERENCES application_status_history (status_history_id) ON DELETE SET NULL,
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);

DROP TRIGGER application_view_notification ON application_status_history;

CREATE OR REPLACE FUNCTION enqueue_notification(recipient BIGINT, event_code TEXT, vacancy_title TEXT, event_id BIGINT)
RETURNS VOID LANGUAGE plpgsql
SET search_path = pg_catalog, public, pg_temp
AS $$
BEGIN
    INSERT INTO application_event_outbox (recipient_id, code, vacancy_title, status_history_id)
    VALUES (recipient, event_code, vacancy_title, event_id);
END;
$$;

CREATE FUNCTION signal_notification() RETURNS TRIGGER LANGUAGE plpgsql
SET search_path = pg_catalog, public, pg_temp
AS $$
BEGIN
    PERFORM pg_notify('hirenoon_notifications', NEW.user_id::text);
    RETURN NULL;
END;
$$;

CREATE TRIGGER notification_changed AFTER INSERT OR UPDATE OF read_at, dismissed_at ON notification
FOR EACH ROW EXECUTE FUNCTION signal_notification();
REVOKE EXECUTE ON FUNCTION signal_notification() FROM PUBLIC;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'hirenoon_application') THEN
        REVOKE SELECT, UPDATE (read_at, is_read, updated_at) ON notification FROM hirenoon_application;
        REVOKE SELECT ON notification_topic FROM hirenoon_application;
        GRANT SELECT, DELETE ON application_event_outbox TO hirenoon_application;
    END IF;
END;
$$;

COMMIT;
